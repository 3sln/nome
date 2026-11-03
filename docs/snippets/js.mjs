import {readFile, writeFile} from 'node:fs/promises';
import {loadFrom, Medium} from '@3sln/nome';

const wasm = await readFile(new URL(import.meta.resolve('@3sln/nome/nome.wasm')));
const nome = await loadFrom(wasm);
const source = await readFile('invoice.html', 'utf8');
const pdf = await nome.engine().render(source, new Medium(794 * 64, 1123 * 64, 1123 * 64));
await writeFile('out.pdf', pdf);
