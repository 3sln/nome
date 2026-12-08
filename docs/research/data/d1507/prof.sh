#!/bin/sh
set -e
cd "$(dirname "$0")"
rm -rf w4; mkdir w4; cp -R drv3/build/rust w4/rust
cp ../../docs/research/data/d1500/instrument.py instr.py
python3 instr.py w4/rust su_fill@substitute sy_fill sparse_block lo_layout_facts gn_generate tp_text_pass_lift pj_project pj_run pj_page_local ep_pages_colour cw_sheet cw_cascade uf_viewport_settle lo_display bt_build rd_printed_frags_reusing tp_text_pass_inc tp_paragraph fl_run ep_flush_window ep_tape_window ep_page_tape ep_paint_inputs ep_tagged_paint_inputs ep_font_records ep_pages
python3 patch.py
cd w4/rust && rustc --edition 2021 -C opt-level=3 -C codegen-units=1 -o ../prof main.rs 2> ../rustc.log || { grep -A8 '^error' ../rustc.log | head -40; exit 1; }
echo built
