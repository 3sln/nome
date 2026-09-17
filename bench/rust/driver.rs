// The timing loop. Not a microbenchmark framework, deliberately: nome has no
// dependencies and a benchmark that needed one would be the first.
//
// WHAT IS CONTROLLED FOR:
//
//   * the two implementations live in an rlib, linked as a separate crate, so
//     nothing here can be inlined into the loop (SPEC 10);
//   * every input and every result goes through `black_box`, so neither the
//     work nor the call can be eliminated;
//   * the whole printable-ASCII range is swept rather than one character,
//     because one character is one segment of the format 4 table and the walk
//     to reach it is most of the cost;
//   * the BEST of several trials is reported. A mean on a developer's machine
//     measures the machine's other work; the minimum is the closest thing to
//     "how fast is this code" that a loop like this can answer.
//
// It answers EQUALITY FIRST. A comparator that disagrees with the code it is
// comparing against is not measuring the same thing, and a benchmark that
// does not check that is a benchmark that will eventually compare a fast
// wrong answer against a slow right one.

use nomebench::{hand, nome::cmap};
use std::hint::black_box;
use std::time::Instant;

const LO: u32 = 0x20;
const HI: u32 = 0x7E;
const TRIALS: usize = 7;
const ROUNDS: usize = 2000;

fn sweep_generated(b: &[u8]) -> i64 {
    let mut acc: i64 = 0;
    for cp in LO..=HI {
        acc += cmap::glyph_for(black_box(b), black_box(cp as i32)) as i64;
    }
    acc
}

fn sweep_hand_scan_all(b: &[u8]) -> i64 {
    let mut acc: i64 = 0;
    for cp in LO..=HI {
        acc += hand::glyph_for_scan_all(black_box(b), black_box(cp)) as i64;
    }
    acc
}

fn sweep_hand(b: &[u8]) -> i64 {
    let mut acc: i64 = 0;
    for cp in LO..=HI {
        acc += hand::glyph_for(black_box(b), black_box(cp)) as i64;
    }
    acc
}

fn sweep_generated_inner(b: &[u8], sub: i32) -> i64 {
    let mut acc: i64 = 0;
    for cp in LO..=HI {
        acc += cmap::glyph_in_format4(black_box(b), black_box(sub), black_box(cp as i32)) as i64;
    }
    acc
}

fn sweep_hand_inner(b: &[u8], sub: usize) -> i64 {
    let mut acc: i64 = 0;
    for cp in LO..=HI {
        acc += hand::glyph_in_format4(black_box(b), black_box(sub), black_box(cp)) as i64;
    }
    acc
}

/// Nanoseconds per lookup, best of `TRIALS`.
fn time(f: &dyn Fn() -> i64) -> f64 {
    let lookups = (HI - LO + 1) as f64 * ROUNDS as f64;
    let mut best = f64::MAX;
    // One trial thrown away: the first touches cold pages and a cold branch
    // predictor, and reporting it would make every run depend on what ran
    // before it.
    for t in 0..=TRIALS {
        let start = Instant::now();
        let mut acc: i64 = 0;
        for _ in 0..ROUNDS {
            acc += black_box(f());
        }
        black_box(acc);
        let ns = start.elapsed().as_nanos() as f64 / lookups;
        if t > 0 && ns < best {
            best = ns;
        }
    }
    best
}

fn main() {
    let path = std::env::args().nth(1).expect("usage: bench <font>");
    let b = std::fs::read(&path).expect("font");

    // 1. The comparator must agree, over the whole sweep, before anything is
    //    timed.
    let cmap_off = cmap::table_of(&b, 0x636D6170);
    let sub_gen = cmap::unicode_subtable(&b, cmap_off);
    let sub_hand = hand::unicode_subtable(&b, hand::table_offset(&b, 0x636D6170).expect("cmap"))
        .expect("subtable");
    if sub_gen as usize != sub_hand {
        println!("  FAIL the two disagree about which subtable: {sub_gen} and {sub_hand}");
        std::process::exit(1);
    }
    let mut disagreements = 0;
    for cp in LO..=HI {
        let g = cmap::glyph_for(&b, cp as i32);
        let h = hand::glyph_for(&b, cp) as i32;
        if g != h {
            if disagreements < 5 {
                println!("  FAIL U+{cp:04X}: generated {g}, hand-written {h}");
            }
            disagreements += 1;
        }
    }
    if disagreements > 0 {
        println!("  FAIL the comparator does not compute the same thing ({disagreements} of 95)");
        std::process::exit(1);
    }
    println!("  ok   the comparator answers what the generated code answers, over 95 codepoints");

    // 2. Then the numbers.
    let whole_gen = time(&|| sweep_generated(&b));
    let whole_hand = time(&|| sweep_hand(&b));
    let inner_gen = time(&|| sweep_generated_inner(&b, sub_gen));
    let inner_hand = time(&|| sweep_hand_inner(&b, sub_hand));
    let whole_all = time(&|| sweep_hand_scan_all(&b));

    let row = |what: &str, g: f64, h: f64| {
        println!(
            "    {:<34} generated {:7.1} ns   hand-written {:7.1} ns   ratio {:.2}",
            what, g, h, g / h
        );
    };
    println!("  cmap format 4, best of {TRIALS} trials of {ROUNDS} sweeps over 95 codepoints:");
    row("glyph_in_format4 (the lookup)", inner_gen, inner_hand);
    row("glyph_for (directory and all)", whole_gen, whole_hand);
    // WHERE THE DIFFERENCE IS, rather than that there is one. The directory
    // holds `table_count` records and `cmap` is at `table_index`; a scan that
    // stops reads the second number and a scan that does not reads the first.
    row("  ...against a scan-all comparator", whole_gen, whole_all);
    println!(
        "    the table directory holds {} records and `cmap` is number {}",
        hand::table_count(&b),
        hand::table_index(&b, 0x636D6170).map_or(-1, |i| i as i32)
    );

    // MATERIALLY WORSE IS MORE THAN TWICE (SPEC 10). A loop like this cannot
    // resolve twenty per cent on a machine doing other things, and a
    // threshold it cannot resolve is one that fails at random. The ratio is
    // printed whatever it is, so a drift towards the line is visible long
    // before it is crossed.
    let worst = (inner_gen / inner_hand).max(whole_gen / whole_hand);
    if worst > 2.0 {
        println!("  FAIL generated code is {worst:.2}x the hand-written comparator");
        std::process::exit(1);
    }
    println!("  ok   generated code is within 2x of hand-written ({worst:.2}x)");
}
