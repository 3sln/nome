use nome::{Config, Engine, Frame, GenError, GenOptions, Generator, Medium};
use std::fs::{self, File};
use std::io::{BufRead, BufReader, Lines};

struct Ledger(Option<Lines<BufReader<File>>>);

impl Generator for Ledger {
    fn next(&mut self, want: usize) -> Result<Option<String>, GenError> {
        let mut chunk = String::new();
        for line in self.0.as_mut().expect("open cursor").take(want.max(1)) {
            chunk.push_str("<tr>");
            for field in line?.split('\t') {
                chunk.push_str("<td>");
                for ch in field.chars() {
                    match ch {
                        '&' => chunk.push_str("&amp;"),
                        '<' => chunk.push_str("&lt;"),
                        '>' => chunk.push_str("&gt;"),
                        _ => chunk.push(ch),
                    }
                }
                chunk.push_str("</td>");
            }
            chunk.push_str("</tr>\n");
        }
        Ok((!chunk.is_empty()).then_some(chunk))
    }

    fn close(&mut self) -> Result<(), GenError> {
        self.0.take(); // drop the file when nome closes the cursor
        Ok(())
    }
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let source = fs::read_to_string("index.html")?;
    let markup = fs::read_to_string("frame.html")?;
    let (head, tail) = markup.split_once("<!--rows-->").ok_or("missing row slot")?;
    let frame = Frame {
        head: head.into(),
        tail: tail.into(),
        ..Frame::default()
    };
    let mut cfg = Config::new();
    cfg.generator(
        "x-ledger",
        move |_| {
            let mut lines = BufReader::new(File::open("ledger.tsv")?).lines();
            lines.next().transpose()?.ok_or("missing ledger header")?;
            Ok((frame.clone(), Box::new(Ledger(Some(lines)))))
        },
        GenOptions::default(),
    );
    let medium = Medium {
        inline: 794 * 64,
        first_room: 1123 * 64,
        next_room: 1123 * 64,
        mode: 0,
        dir: 0,
    };
    fs::write("out.pdf", Engine::new(&cfg).render(&source, medium)?)?;
    Ok(())
}
