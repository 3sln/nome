// The Rust arm of `bb tasks`. See `kin/scripts/tasks`.
mod port;

fn main() {
    let arg = std::env::args().nth(1).unwrap_or_default();
    match arg.as_str() {
        // WHICH RUNNER IS IN FORCE, so the gate can check that the environment
        // reaches the port at all -- a gate that ran the serial runner twice and
        // called it agreement is the failure mode here.
        "which" => println!("{}", if port::tasks_parallel() { "parallel" }
                                  else { "serial" }),
        // RULE 3, ASKED WITH A RUNNER BUILT TO BREAK IT. Each unit sleeps for a time
        // that DECREASES with its index, so completion order is the REVERSE of
        // submission order -- and the answer must still be 0..n-1 in order.
        //
        // A SLEEP AND NOT A SPIN, because a spin on a machine with fewer cores than
        // units completes in submission order anyway and the test would pass by
        // accident of hardware.
        "order" => {
            let got = port::task_run(8, |i| {
                std::thread::sleep(std::time::Duration::from_millis(
                    ((8 - i) * 12) as u64));
                i
            });
            let parts: Vec<String> = got.iter().map(|x| x.to_string()).collect();
            println!("{}", parts.join(","));
        }
        // AND THE RESULTS ARE EACH UNIT'S OWN, which is rules 1 and 2: a task that
        // read another's slot would answer something else here.
        "values" => {
            let got = port::task_run(6, |i| i * i + 1);
            let parts: Vec<String> = got.iter().map(|x| x.to_string()).collect();
            println!("{}", parts.join(","));
        }
        // NOUGHT UNITS IS NOUGHT RESULTS and not a panic, which a caller with an
        // empty list should not have to check for.
        "empty" => {
            let got: Vec<i32> = port::task_run(0, |_| 0);
            println!("{}", got.len());
        }
        _ => println!("?"),
    }
}
