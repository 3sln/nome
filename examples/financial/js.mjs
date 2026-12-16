import { open, readFile, writeFile } from 'node:fs/promises';
import { loadFrom, Medium } from '@3sln/nome';

const wasm = await readFile(new URL(import.meta.resolve('@3sln/nome/nome.wasm')));
const nome = await loadFrom(wasm);
const [head, tail] = (await readFile('frame.html', 'utf8')).split('<!--rows-->');
const escape = value => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
const cfg = nome.config().generator('x-ledger', async () => {
  const file = await open('ledger.tsv');
  const lines = file.readLines({ autoClose: false });
  const cursor = lines[Symbol.asyncIterator]();
  try {
    if ((await cursor.next()).done) throw new Error('missing ledger header');
  } catch (error) {
    await file.close();
    throw error;
  }
  return {
    head, tail,
    rows: {
      async next(want) {
        let chunk = '';
        for (let i = 0; i < Math.max(want, 1); i++) {
          const { value, done } = await cursor.next();
          if (done) break;
          chunk += '<tr>' + value.split('\t').map(field => '<td>' + escape(field) + '</td>').join('') + '</tr>\n';
        }
        return chunk ? { value: chunk } : { done: true };
      },
      async close() {
        lines.close();
        await file.close();
      },
    },
  };
});
const pdf = await cfg.build().render(await readFile('index.html', 'utf8'), new Medium(794 * 64, 1123 * 64, 1123 * 64));
await writeFile('out.pdf', pdf);
