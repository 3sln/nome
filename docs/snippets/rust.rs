use nome::{Config, Engine, Medium};

fn main() -> std::io::Result<()> {
    let source = std::fs::read_to_string("invoice.html")?;
    let config = Config::new();
    let engine = Engine::new(&config);
    let medium = Medium {
        inline: 794 * 64, first_room: 1123 * 64, next_room: 1123 * 64,
        mode: 0, dir: 0,
    };
    std::fs::write("out.pdf", engine.render(&source, medium))
}
