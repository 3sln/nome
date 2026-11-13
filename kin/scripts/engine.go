package main

// Does the embedder-facing API do what SPEC §8 says?
//
// Every other gate reaches into kin directly and wires the stages itself.
// This one calls `nome.New` and `engine.Expand` the way an embedder would,
// which is the only way to find out whether the pieces compose — and the
// first two things it found were that they did not.

import (
 "sort"
	"encoding/json"
	"bytes"
	"compress/zlib"
 "encoding/hex"
	"fmt"
	"html"
	"hash/crc32"
	"io"
	"math"
	"math/big"
 neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"nome/adjoin"
	"nome/blocklayout"
	"nome/boxtree"
	"nome/cascade"
 "nome/cmap"
 "nome/fuzzharness"
 "nome/base64"
 "time"
	"nome/display"
	"nome/displaylist"
	"nome/dom"
	"nome/marker"
	"nome/metrics"
 "nome/mathpass"
 "nome/otmath"
	nomeapi "nome/nome"
	"nome/port"
	"nome/resources"
	"nome/sizing"
	"nome/srcset"
	"nome/tags"
	"nome/wm"
)

func main() {
	filter, verbose := os.Args[2], os.Args[3]
	pass, fail := 0, 0
	check := func(name string, got, want string) {
		if filter != "" && !strings.Contains(name, filter) {
			return
		}
		if got == want {
			pass++
			return
		}
		fail++
		if verbose == "-v" {
			fmt.Printf("    %s\n      want %q\n      got  %q\n",
				name, want, got)
		}
	}

    // D1207: css-syntax-3 4.3.2 consumes and discards comments, so a comment
    // inside a declaration value separates tokens and contributes no bytes.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        d:=e.Expand(`<style>#c1{background-color:rgb(10/* comment */175/* comment */10/100%)}`+
            `#c2{color:/*x*/red}</style><p id=c1>a</p><p id=c2>b</p>`+
            `<p id=c3 style="margin-top:4px /* reset */">c</p>`)
        check("comments: a comment between colour channels is a separator",d.Value(byID(d,"c1"),"background-color"),"rgb(10 175 10/100%)")
        check("comments: a leading comment leaves the keyword",d.Value(byID(d,"c2"),"color"),"red")
        check("comments: a trailing inline comment is not part of the length",d.Value(byID(d,"c3"),"margin-top"),"4px")
    }

    // D1209: white space that collapses away generates no anonymous block
    // (CSS 2.1 9.2.2.1), so it is no sibling for css-break-3 3.1.1.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        pages:=func(html string) string {
            d:=e.Expand(`<html><head><style>body{margin:0}</style></head><body>`+html+`</body></html>`)
            return fmt.Sprint(e.Project(d,nomeapi.Medium{Inline:6400,FirstRoom:6400,NextRoom:6400}).Pages())
        }
        check("blank blocks: a last child's page break before trailing white space adds no page",pages("<div style='break-after:page'>Page</div>\n"),"1")
        check("blank blocks: the value still travels out to the container",pages("<div><div style='break-after:page'>a</div> </div><p>b</p>"),"2")
        check("blank blocks: a first child's page break after leading white space adds no page",pages("<div> <div style='break-before:page'>a</div></div>"),"1")
        check("blank blocks: a preserved newline is content and keeps its page",pages("<div style='white-space:pre-line'><div style='break-after:page'>a</div>\n</div>"),"2")
    }

    // D1210: css-backgrounds-3 2.11.1/2.11.2 and css-page-3 3.1 -- the root's
    // background, or body's when the root's is transparent with no image,
    // paints the page box's border box (the page area) under everything.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        page:=func(html string) string { return string(readable(e.Render(html,nomeapi.Medium{Inline:6400,FirstRoom:6400,NextRoom:6400}))) }
        fill:=func(rgb string) string { return rgb+" rg\n0 75 m\n75 75 l\n75 0 l\n0 0 l\nh\nf" }
        green:=page(`<style>body{margin:0;background:green}</style><p>x</p>`)
        check("canvas: body's background propagates to the page",fmt.Sprint(strings.Contains(green,fill("0 0.5 0"))),"true")
        check("canvas: and body itself paints nothing more",fmt.Sprint(strings.Count(green,"0 0.5 0 rg")),"1")
        both:=page(`<style>html{background:red}body{margin:0;background:green}</style><p>x</p>`)
        check("canvas: a root background is the canvas's",fmt.Sprint(strings.Contains(both,fill("0.99609375 0 0"))),"true")
        check("canvas: and body keeps its own box",fmt.Sprint(strings.Contains(both,fill("0 0.5 0")),strings.Count(both,"0 0.5 0 rg")),"false 1")
        check("canvas: a root image stops the propagation",fmt.Sprint(strings.Contains(page(`<style>html{background-image:linear-gradient(red,red)}body{margin:0;background:green}</style><p>x</p>`),fill("0 0.5 0"))),"false")
        check("canvas: no background paints no canvas",fmt.Sprint(strings.Contains(page(`<style>body{margin:0}</style><p>x</p>`),"0 75 m\n75 75 l\n75 0 l\n0 0 l")),"false")
    }
    // D1211: css-values-4 6.1 -- a unitless zero is a <length>, so
    // `font-size: 0` is a zero size (WPT font-size-zero-1) and not the parent's.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        page:=func(html string) string { return string(readable(e.Render(html,nomeapi.Medium{Inline:38400,FirstRoom:38400,NextRoom:38400}))) }
        lines:=func(html string) string {
            ys:=map[string]bool{};for _,m:=range regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllStringSubmatch(page(html),-1) {ys[m[1]]=true}
            out:=[]string{};for y:=range ys {out=append(out,y)};sort.Strings(out);return strings.Join(out," ")
        }
        css:=`<style>body{line-height:1.2;margin:0}p{margin:1em 0}</style>`
        check("zero font: a unitless zero is the same size as 0px",fmt.Sprint(page(css+`<p style="font-size:0">zero</p>`)==page(css+`<p style="font-size:0px">zero</p>`)),"true")
        check("zero font: its paragraph has no height and its margins are zero",lines(css+`<p>before</p><p style="font-size:0">zero</p><p>after</p>`),lines(css+`<p style="margin-bottom:2em">before</p><p>after</p>`))
    }

    // D1213: css-values-4 6.1.1 -- `ch` is the advance of `0` and `ex` the
    // x-height of the PRIMARY font, half an em only when that font has no
    // such glyph or metric. Widths in LU (px*64) of every red fill, x:width.
    // Cousine `0` 1229/2048 em, Tinos `0` 1024/2048 and sxHeight 940/2048,
    // Ahem 1000/1000 and 800/1000, LookupsLatin has no `0` but sxHeight
    // 1082/2048. 32px = 2048 LU, so a Cousine ch is 1229 LU.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/f/"
        cfg.Resolver("https",func(u string) resources.Outcome {
            b,err:=os.ReadFile(filepath.Join(os.Args[1],"..",strings.TrimPrefix(u,"https://example.org/f/")));if err!=nil {return resources.Outcome{}}
            return resources.Outcome{Kind:resources.Found,Bytes:b}})
        g:=nomeapi.New(cfg)
        red:=func(css, body string) string {
            d:=g.Expand(`<style>@font-face{font-family:Ahem;src:url(wpt/fonts/Ahem.ttf)}@font-face{font-family:NoZero;src:url(fonts/LookupsLatin.ttf)}body{margin:0}#r{height:4px;background:red}`+css+`</style>`+body);d.Resolve(g)
            pr:=g.Project(d,nomeapi.Medium{Inline:51200,FirstRoom:51200,NextRoom:51200,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()})
            t:=port.NewCells();pr.DisplayList(g,d,0,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=-65536 {continue}
                p:=displaylist.DlFillPathAt(t,a);lo,hi:=port.CellsAt(t,p+2),port.CellsAt(t,p+2)
                for k:=int32(1);k<4;k++ {x:=port.CellsAt(t,p+2+k*2);if x<lo {lo=x};if x>hi {hi=x}}
                out=append(out,fmt.Sprint(lo,":",hi-lo))
            };return strings.Join(out," ")
        }
        box:=`<div id=r></div>`
        check("unit metrics: ch is the advance of 0 in the monospace face",red(`#r{font:32px monospace;width:16ch}`,box),"0:19664")
        check("unit metrics: the serif face's 0 is half an em",red(`#r{font:32px serif;width:16ch}`,box),"0:16384")
        check("unit metrics: ex is the face's x-height",red(`#r{font:32px serif;width:10ex}`,box),"0:9400")
        check("unit metrics: an author face's ex and ch",red(`#r{font:20px Ahem;width:10ex;margin-left:1ch}`,box),"1280:10240")
        check("unit metrics: a face with no 0 falls back for ch only",red(`#r{font:32px NoZero;width:16ch;margin-left:1ex}`,box),"1082:16384")
        check("unit metrics: font-size in ch is the parent's",red(`#p{font:32px monospace}#r{font-family:serif;font-size:2ch;width:1em}`,`<div id=p>`+box+`</div>`),"0:2458")
        check("unit metrics: a percentage sum keeps the font's ch",red(`#r{font:32px monospace;width:calc(50% + 2ch)}`,box),"0:28058")
        check("unit metrics: a late branch keeps the font's ch",red(`#r{font:32px monospace;width:10px;margin-left:max(1%,4ch)}`,box),"4916:640")
    }

    // D1214: css-break-3 4.4 -- a definite block size is consumed across
    // fragments: a box whose content fits but whose size passes the page
    // fills the page and carries the rest (pages 200px = 12800 LU). And
    // css-break-3 2.1 / css-position-3 3.1: an absolute box is positioned
    // against its whole fragmented containing block and drawn on the page its
    // offset falls in. Blue fills as x,y,w,h on one page.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        doc:=func(body string) *nomeapi.Document { return e.Expand(`<style>body{margin:0}p{margin:0}.b{background:blue}</style>`+body) }
        pages:=func(body string) string { return fmt.Sprint(e.Project(doc(body),med).Pages()) }
        blue:=func(body string, page int32) string {
            d:=doc(body);pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,page,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=-16776961 {continue}
                p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
            };return strings.Join(out," ")
        }
        tall:=`<div style="height:400px"></div><div class=b style="height:50px"></div>`
        check("carried size: an empty 400px block takes two 200px pages",pages(tall),"3")
        check("carried size: and its sibling starts the third page",blue(tall,2),"0,0,25600,3200")
        check("carried size: content that fits does not end the box",pages(`<div style="height:400px"><p>x</p></div><div style="height:50px"></div>`),"3")
        check("carried size: the next page holds only what is left",blue(`<div style="height:300px"></div><div class=b style="height:50px"></div>`,1),"0,6400,25600,3200")
        check("carried size: a minimum height carries the same way",pages(`<div style="min-height:400px"><p>x</p></div><div style="height:50px"></div>`),"3")
        // D1216: css-break-3 4.1's class C break points and 5.3 -- a box a
        // fresh page would hold also fills the rest of this one (it moved
        // whole until D1216); the 50px left of its 100px follow on page two.
        check("carried size: a block a fresh page would hold fills this page first",blue(`<div style="height:150px"></div><div class=b style="height:100px"></div>`,1),"0,0,25600,3200")
        check("carried size: the end border comes after the remainder",blue(`<div style="height:400px;border:10px solid red"></div><div class=b style="height:50px"></div>`,2),"0,1280,25600,3200")
        check("carried size: overflow hidden with a height stays monolithic",pages(`<div style="height:400px;overflow:hidden"></div><div style="height:50px"></div>`),"2")
        // D1217: a column is a fragmentainer too (css-break-3 2), so the
        // 300px block fills column one and its 100px rest heads column two;
        // it overflowed column one whole until D1217.
        check("carried size: a column carries the rest as a page does",blue(`<div style="columns:2;column-gap:0;column-fill:auto;height:200px"><div style="height:300px"></div><div class=b style="height:50px"></div></div>`,0),"12800,6400,12800,3200")
        cb:=func(inset string) string { return `<div style="position:relative"><div class=b style="position:absolute;`+inset+`;left:50px;width:50px;height:100px"></div><div style="height:400px"></div><div style="height:100px"></div></div>` }
        check("fragmented containing block: bottom 0 is the foot of the whole box",blue(cb("bottom:0"),2),"3200,0,3200,6400")
        check("fragmented containing block: and nothing is drawn on the first page",blue(cb("bottom:0"),0),"")
        check("fragmented containing block: top 250px lands on the second page",blue(cb("top:250px"),1),"3200,3200,3200,6400")
        check("fragmented containing block: an offset on the first page stays there",blue(cb("top:10px"),0),"3200,640,3200,6400")
    }

    // D1215: css-break-3 4.4 -- a definite block size is consumed across
    // fragments whatever broke it: a box whose CONTENT broke fills the page
    // up to what is left of its size, and the next fragment takes only the
    // rest (pages 200px = 12800 LU). Blue fills as x,y,w,h on one page.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        doc:=func(body string) *nomeapi.Document { return e.Expand(`<style>body{margin:0}p{margin:0}.b{background:blue}</style>`+body) }
        pages:=func(body string) string { return fmt.Sprint(e.Project(doc(body),med).Pages()) }
        blue:=func(body string, page int32) string {
            d:=doc(body);pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,page,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=-16776961 {continue}
                p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
            };return strings.Join(out," ")
        }
        broke:=`<div class=b style="height:400px"><div style="height:300px"></div></div><div style="height:50px"></div>`
        check("consumed size: a box whose content broke fills page one only",blue(broke,0),"0,0,25600,12800")
        check("consumed size: and page two holds the 200px left, not 400px again",blue(broke,1),"0,0,25600,12800")
        check("consumed size: and its sibling starts the third page",pages(broke),"3")
        long:=`<div class=b style="height:600px"><div style="height:300px"></div></div><div style="height:50px"></div>`
        check("consumed size: content done on page two, the rest goes on to page three",blue(long,2),"0,0,25600,12800")
        check("consumed size: and the sibling to page four",pages(long),"4")
        check("consumed size: a minimum is no ceiling for the content after it",blue(`<div class=b style="min-height:300px"><div style="height:250px"></div><div style="height:120px"></div></div>`,1),"0,0,25600,10880")
        forced:=`<div class=b style="height:400px"><div style="height:50px"></div><div style="height:20px;break-before:page"></div></div><div style="height:50px"></div>`
        check("consumed size: a forced break inside fills the page",blue(forced,0),"0,0,25600,12800")
        check("consumed size: and the rest of the size follows it",blue(forced,1)+" "+pages(forced),"0,0,25600,12800 3")
        check("consumed size: the end border comes after the whole remainder",blue(`<div class=b style="height:400px;border-bottom:10px solid red"><div style="height:300px"></div></div>`,2),"0,0,25600,640")
    }

    // D1216: css-break-3 4.1/5.3 -- a box a fresh page would hold breaks at
    // its class C point like any other: it fills the rest of this page and
    // its rest heads the next (pages 200px = 12800 LU; fills x,y,w,h).
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        doc:=func(body string) *nomeapi.Document { return e.Expand(`<style>body{margin:0}p{margin:0}.b{background:blue}.r{background:red}</style>`+body) }
        fills:=func(body string, page int32, colour int32) string {
            d:=doc(body);pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,page,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=colour {continue}
                p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
            };return strings.Join(out," ")
        }
        blue:=func(body string, page int32) string { return fills(body,page,-16776961) }
        red:=func(body string, page int32) string { return fills(body,page,-65536) }
        fresh:=`<div style="height:150px"></div><div class=b style="height:100px"></div><div class=r style="height:20px"></div>`
        check("fresh page: a box a fresh page would hold fills the rest of this one",blue(fresh,0),"0,9600,25600,3200")
        check("fresh page: and its rest heads the next, with what follows after it",blue(fresh,1)+" "+red(fresh,1),"0,0,25600,3200 0,3200,25600,1280")
        check("fresh page: break-inside avoid still moves it whole",blue(`<div style="height:150px"></div><div class=b style="height:100px;break-inside:avoid"></div>`,1),"0,0,25600,6400")
        check("fresh page: overflow hidden with a height stays monolithic",blue(`<div style="height:150px"></div><div class=b style="height:100px;overflow:hidden"></div>`,1),"0,0,25600,6400")
        check("fresh page: a box with no room left moves whole",blue(`<div style="height:200px"></div><div class=b style="height:100px"></div>`,1),"0,0,25600,6400")
    }

    // D1217: css-break-3 2 -- a multicol column is a fragmentainer, so a
    // definite size is consumed across columns as across pages (200px pages;
    // two 100px columns, no gap; fills x,y,w,h).
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        doc:=func(body string) *nomeapi.Document { return e.Expand(`<style>body{margin:0}p{margin:0}.b{background:blue}</style>`+body) }
        blue:=func(body string, page int32) string {
            d:=doc(body);pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,page,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=-16776961 {continue}
                p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
            };return strings.Join(out," ")
        }
        mc:=func(style, body string) string { return `<div style="columns:2;column-gap:0;`+style+`">`+body+`</div>` }
        check("column carry: a 300px box fills column one and its rest heads column two",blue(mc("column-fill:auto;height:200px",`<div class=b style="height:300px"></div>`),0),"0,0,12800,12800 12800,0,12800,6400")
        check("column carry: balanced columns share it",blue(mc("",`<div class=b style="height:300px"></div>`),0),"0,0,12800,9600 12800,0,12800,9600")
        check("column carry: a box whose content broke takes only its rest",blue(mc("column-fill:auto;height:200px",`<div class=b style="height:300px"><div style="height:250px"></div></div>`),0),"0,0,12800,12800 12800,0,12800,6400")
        check("column carry: break-inside avoid keeps it whole in its column",blue(mc("column-fill:auto;height:200px",`<div style="height:100px"></div><div class=b style="height:150px;break-inside:avoid"></div>`),0),"12800,0,12800,9600")
    }

    // D1218: css-break-3 2.1 -- content overflowing a fixed-size box is a
    // parallel flow: it breaks at the fragmentainer's end and carries on at
    // the next one's top, while the box ends where its size does and what
    // follows it keeps its place. Pages 200px = 12800 LU; fills x,y,w,h.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        doc:=func(body string) *nomeapi.Document { return e.Expand(`<style>body{margin:0}p{margin:0}.b{background:blue}.r{background:red}</style>`+body) }
        pages:=func(body string) string { return fmt.Sprint(e.Project(doc(body),med).Pages()) }
        fills:=func(body string, page int32, colour int32) string {
            d:=doc(body);pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,page,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=colour {continue}
                p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
            };return strings.Join(out," ")
        }
        blue:=func(body string, page int32) string { return fills(body,page,-16776961) }
        red:=func(body string, page int32) string { return fills(body,page,-65536) }
        spill:=`<div class=r style="height:100px"><div class=b style="height:500px"></div></div><div class=r style="height:50px"></div>`
        check("overflow flow: content past a fixed-size box breaks at the page",blue(spill,0),"0,0,25600,12800")
        check("overflow flow: and what follows the box keeps its place below it",red(spill,0),"0,0,25600,6400 0,6400,25600,3200")
        check("overflow flow: the overflow carries on at the next pages' tops",blue(spill,1)+" "+blue(spill,2)+" "+pages(spill),"0,0,25600,12800 0,0,25600,6400 3")
        check("overflow flow: the spent box takes no room there",red(spill,1),"0,0,25600,0")
        spillb:=`<div class=r style="height:100px;border-bottom:10px solid black"><div class=b style="height:500px"></div></div>`
        check("overflow flow: and draws no second end edge where its overflow ends",red(spillb,0)+" | "+red(spillb,2),"0,0,25600,7040 | 0,0,25600,0")
        gap:=`<div class=r style="height:100px"><div style="height:150px"></div><div class=b style="height:200px"></div></div><div class=r style="height:50px"></div>`
        check("overflow flow: an overflowing child crossing the page breaks there",blue(gap,0)+" | "+blue(gap,1),"0,9600,25600,3200 | 0,0,25600,9600")
        nest:=`<div><div class=r style="height:100px"><div class=b style="height:500px"></div></div></div><div class=r style="height:50px"></div>`
        check("overflow flow: found through an auto-height ancestor",blue(nest,1),"0,0,25600,12800")
        check("overflow flow: overflow hidden clips and stays on its page",pages(`<div style="height:100px;overflow:hidden"><div style="height:500px"></div></div>`),"1")
        check("overflow flow: so does overflow clip with a height, which is monolithic",pages(`<div style="height:100px;overflow:clip"><div style="height:500px"></div></div>`),"1")
        check("overflow flow: a clipped box that does not fit moves whole",blue(`<div style="height:150px"></div><div class=b style="height:100px;overflow:clip"></div>`,1),"0,0,25600,6400")
        border:=`<div style="height:150px"></div><div class=r style="height:100px;border-bottom:10px solid black"><div class=b style="height:200px"></div></div><div class=r style="height:50px"></div>`
        check("overflow flow: a box whose rest passes the page fills it first",red(border,0),"0,9600,25600,3200")
        check("overflow flow: then ends with its border, its overflow beside what follows",red(border,1)+" | "+blue(border,1),"0,0,25600,3840 0,3840,25600,3200 | 0,0,25600,9600")
        cols:=`<div style="columns:4;column-gap:0;column-fill:auto;height:100px;width:400px"><div class=r style="height:50px"></div><div class=r style="height:100px"><div style="height:150px"></div><div class=b style="height:200px"></div></div><div class=r style="height:50px"></div></div>`
        check("overflow flow: in columns, what follows the box stays in column two",red(cols,0),"0,0,6400,3200 0,3200,6400,3200 6400,0,6400,3200 12800,0,6400,0 19200,0,6400,0 6400,3200,6400,3200")
        check("overflow flow: and the overflow takes columns three and four",blue(cols,0),"12800,0,6400,6400 19200,0,6400,6400")
    }

    // D1220: inline-block sizing. CSS 2.1 10.6.6 / 10.8.1 -- an empty
    // inline-block takes its own height (within min/max-height, box-sizing
    // honoured) and, having no line boxes, sits on its bottom margin edge;
    // 10.3.9 / css-sizing-3 -- a percentage width is its containing block's,
    // not shrink-to-fit; 10.5 -- a percentage height against a definite
    // containing block, and its children's against its own height. LU
    // (px*64); fills x,y,w,h; containers 200px wide.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        fills:=func(body string, colour int32) string {
            d:=e.Expand(`<style>body{margin:0}p{margin:0}.b{background:blue}.r{background:red}</style>`+body);d.Resolve(e)
            pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=colour {continue}
                p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
            };return strings.Join(out," ")
        }
        blue:=func(body string) string { return fills(body,-16776961) }
        red:=func(body string) string { return fills(body,-65536) }
        in200:=func(st, inner string) string { return `<div style="width:200px"><span class=b style="display:inline-block;`+st+`">`+inner+`</span></div>` }
        check("inline-block size: an empty one takes its height",blue(in200("width:100px;height:50px","")),"0,0,6400,3200")
        check("inline-block size: and min-height and max-height bound it",blue(in200("width:10px;height:10px;min-height:30px",""))+" "+blue(in200("width:10px;height:80px;max-height:30px","")),"0,0,640,1920 0,0,640,1920")
        check("inline-block size: border-box takes its padding out of the height",blue(in200("width:100px;height:50px;padding:10px;box-sizing:border-box",""))+" "+blue(in200("width:100px;height:50px;padding:10px;box-sizing:border-box","x")),"0,0,6400,3200 0,0,6400,3200")
        check("inline-block size: an auto height is nought, not the line's",blue(in200("width:100px;padding:0 10px","")),"0,913,7680,0")
        // 16px/20px serif: the strut's ascent is 913 LU; the empty box's
        // bottom margin edge is the baseline, so x's background (its content
        // area, ascent 913) starts 913 above 50px, and the next line follows
        // the 50px box, as it does for a 50px box holding text.
        line:=func(st, inner string) string { return `<div style="width:200px;height:100px;font:16px/20px serif"><span class=r>x</span><span class=b style="display:inline-block;width:10px;`+st+`">`+inner+`</span><br><span class=r>z</span></div>` }
        check("inline-block size: an empty one sits on its bottom margin edge",red(line("height:50px","")),"0,2287,512,1135 0,3567,455,1135")
        check("inline-block size: a percentage width is the containing block's",blue(in200("width:100%;height:50px",""))+" "+blue(in200("width:50%","x"))+" "+blue(in200("width:calc(50% + 10px)","x")),"0,0,12800,3200 0,0,6400,1135 0,0,7040,1135")
        check("inline-block size: with padding outside it, or inside it with border-box",blue(in200("width:100%;padding:0 10px","x"))+" "+blue(in200("width:100%;padding:0 10px;box-sizing:border-box","x")),"0,0,14080,1135 0,0,12800,1135")
        check("inline-block size: and min-width and max-width bound it",blue(in200("width:100%;max-width:120px","x"))+" "+blue(in200("width:10%;min-width:50%","x")),"0,0,7680,1135 0,0,6400,1135")
        check("inline-block size: a percentage of a definite-width inline-block",blue(`<div style="width:200px"><span style="display:inline-block;width:100px"><span class=b style="display:inline-block;width:50%">x</span></span></div>`),"0,0,3200,1135")
        // css-sizing-3 5.2.1: inside a shrink-to-fit box the percentage
        // contributes as auto, so the box shrinks round its text (8px).
        check("inline-block size: inside a shrink-to-fit one it still shrinks",blue(`<div style="width:200px"><span style="display:inline-block"><span class=b style="display:inline-block;width:100%">x</span></span></div>`),"0,0,512,1135")
        check("inline-block size: a percentage height measures its line like a length",red(line("height:50%",""))+" | "+red(line("height:50%","y")),"0,2287,512,1135 0,3567,455,1135 | 0,72,512,1135 0,3272,455,1135")
        check("inline-block size: and its children's percentages are of its own height",red(`<div style="height:100px"><span style="display:inline-block;width:20px;height:80px"><div class=r style="height:50%"></div>x</span></div>`),"0,0,1280,2560")
        check("inline-block size: an empty form control keeps the line's metrics",red(`<div style="width:200px;font:16px/20px serif"><span class=r>x</span><select></select><button></button></div>`),"0,72,512,1135")
    }

    // D1222: a picture's percentage size and its clamps. CSS 2.1 10.3.2 /
    // 10.6.2 -- a percentage width is the containing block's and the height
    // follows from the natural ratio; 10.4's table -- with both sizes `auto`,
    // a clamp keeps the ratio; css-sizing-3 5.2.1 -- a percentage contributes
    // as `auto` (the natural width) to a shrinking container. a.png is 40x20,
    // big.png 800x400, a.svg 40x20; LU (px*64); images x,y,w,h; 200px wide.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/i/"
        cfg.Resolver("https",func(u string) resources.Outcome {
            if strings.HasSuffix(u,".svg") {return resources.Outcome{Kind:resources.Found,Bytes:[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20" viewBox="0 0 40 20"><rect width="40" height="20" fill="red"/></svg>`)}}
            if strings.HasSuffix(u,"big.png") {return resources.Outcome{Kind:resources.Found,Bytes:onePNG(800,400)}}
            return resources.Outcome{Kind:resources.Found,Bytes:onePNG(40,20)}
        })
        g:=nomeapi.New(cfg)
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        pics:=func(body string) string {
            d:=g.Expand(`<style>body{margin:0}</style>`+body);d.Resolve(g)
            pr:=g.Project(d,med);t:=port.NewCells();pr.DisplayList(g,d,0,t);var out []string
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                if displaylist.DlOp(t,a)!=displaylist.DlImage() {continue}
                out=append(out,fmt.Sprint(displaylist.DlImageX(t,a),",",displaylist.DlImageY(t,a),",",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a)))
            };return strings.Join(out," ")
        }
        in200:=func(img string) string { return `<div style="width:200px">`+img+`</div>` }
        check("picture size: a block picture's percentage width keeps its ratio",pics(in200(`<img src=a.png style="display:block;width:100%">`)),"0,0,12800,6400")
        check("picture size: and an inline one's is drawn, of its containing block",pics(in200(`<img src=a.png style="width:100%">`))+" "+pics(in200(`<img src=a.png style="width:50%">x`)),"0,0,12800,6400 0,0,6400,3200")
        check("picture size: an SVG picture's too",pics(in200(`<img src=a.svg style="width:100%">`))+" "+pics(in200(`<img src=a.svg style="display:block;width:50%">`)),"0,0,12800,6400 0,0,6400,3200")
        check("picture size: a percentage height of a definite one sets the width",pics(`<div style="width:200px;height:100px"><img src=a.png style="display:block;height:50%"></div>`),"0,0,6400,3200")
        check("picture size: max-width 100% scales a large one down whole",pics(in200(`<img src=big.png style="max-width:100%">`))+" "+pics(in200(`<img src=big.png style="display:block;max-width:100%">`)),"0,0,12800,6400 0,0,12800,6400")
        // CD37 (with CD36): a `width:100%` picture in a block in a column
        // flex container that is a grid item is a percentage of the grid
        // area's width -- 100px of a 200px grid's two columns, 50px high --
        // once the flex container is laid out against its area.
        check("CD37: a wrapped percentage picture in a flex grid item fills its area",pics(`<div style="display:grid;grid-template-columns:1fr 1fr;width:200px"><div style="display:flex;flex-direction:column"><div><img src=a.png style="width:100%"></div></div><div></div></div>`),"0,0,6400,3200")
        // CD41, css-flexbox-1 4.5: a replaced flex item's automatic minimum
        // is the smaller of its specified size suggestion and its content
        // size suggestion -- its natural size, or transferred through its
        // ratio from a definite height. A 150px-wide 2:1 picture beside a
        // rigid 150px box in a 200px row shrinks to 60px with height 30px
        // (transferred) and to 50px without (its natural 40px is lower);
        // nome had no ratio for a picture without an `aspect-ratio`
        // declaration, so it never shrank. min-width 150px, the control.
        cd41:=func(img string) string { return pics(`<div style="display:flex;width:200px"><img src=a.png style="`+img+`"><div style="width:150px;flex:none"></div></div>`) }
        check("CD41: a replaced item shrinks to its transferred size",cd41("width:150px;height:30px"),"0,0,3840,1920")
        check("CD41: or to where it must, above its natural size",cd41("width:150px"),"0,0,3200,1600")
        check("CD41: min-width holds it",cd41("width:150px;min-width:150px"),"0,0,9600,4800")
        // And css-flexbox-1 9.4 step 11: a picture whose `height` is `auto`
        // is stretched to its line (a 60px box beside it), its ratio
        // notwithstanding, as Chrome draws it -- the natural ratio made
        // its height definite to the facts, as an `aspect-ratio` did.
        // `align-self: flex-start` keeps the ratio, the control.
        cd41s:=func(img string) string { return pics(`<div style="display:flex;width:200px"><img src=a.png style="width:40px;`+img+`"><div style="height:60px;width:10px"></div></div>`) }
        check("CD41: a picture is stretched to its flex line",cd41s(""),"0,0,2560,3840")
        check("CD41: one with an aspect-ratio too",cd41s("aspect-ratio:2/1"),"0,0,2560,3840")
        check("CD41: flex-start keeps its ratio",cd41s("align-self:flex-start"),"0,0,2560,1280")
        check("picture size: and clamps a length width, the height following",pics(in200(`<img src=big.png style="width:800px;max-width:100%">`)),"0,0,12800,6400")
        check("picture size: max-height keeps the ratio too, and min-width",pics(in200(`<img src=big.png style="max-height:50px">`))+" "+pics(in200(`<img src=a.png style="min-width:100px">`)),"0,0,6400,3200 0,0,6400,3200")
        check("picture size: a picture inside its clamps keeps its natural size",pics(in200(`<img src=a.png style="max-width:100%">`)),"0,0,2560,1280")
        check("picture size: in a shrinking table cell a percentage is the natural width",pics(`<table><tr><td><img src=a.png style="width:100%"></td></tr></table>`),"192,192,2560,1280")
    }

    // D1223: a replaced element inside an atomic inline is drawn. The text
    // pass files a picture on an inline-block's line under the inline-block's
    // own paragraph, which `rd-inline-blocks` places only after
    // `rd-place-atomics` has looked for owners -- so it found none and the
    // picture (or checkbox) was never drawn. A positioned box's inline-blocks
    // were placed only beside an SVG or MathML. And a flex or grid item is
    // its container's to place: the paragraph row drew it again at the line's
    // start. `x` is 8px (512 LU); a.png and a.svg 40x20; LU; images x,y,w,h.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/i/"
        cfg.Resolver("https",func(u string) resources.Outcome {
            if strings.HasSuffix(u,".svg") {return resources.Outcome{Kind:resources.Found,Bytes:[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20" viewBox="0 0 40 20"><rect width="40" height="20" fill="red"/></svg>`)}}
            return resources.Outcome{Kind:resources.Found,Bytes:onePNG(40,20)}
        })
        g:=nomeapi.New(cfg)
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        tape:=func(body string) (int,int,string) {
            d:=g.Expand(`<style>body{margin:0}</style>`+body);d.Resolve(g)
            pr:=g.Project(d,med);t:=port.NewCells();pr.DisplayList(g,d,0,t);var out []string;fills,glyphs:=0,0
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                switch displaylist.DlOp(t,a) {
                case displaylist.DlFill(): fills++
                case displaylist.DlGlyphs(), 29: glyphs++ // 29: `dl-put-text-run`'s
                case displaylist.DlImage(): out=append(out,fmt.Sprint(displaylist.DlImageX(t,a),",",displaylist.DlImageY(t,a),",",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a)))
                }
            };return fills,glyphs,strings.Join(out," ")
        }
        pics:=func(bodies ...string) string { var r []string; for _,b:=range bodies {_,_,im:=tape(b);r=append(r,"["+im+"]")}; return strings.Join(r," ") }
        // What `inner` adds to `wrap`'s fills and glyph runs (both opcodes), against `x` alone.
        adds:=func(wrap, inner string) string {
            f1,g1,_:=tape(strings.Replace(wrap,"%",`x`+inner,1));f0,g0,_:=tape(strings.Replace(wrap,"%",`x`,1))
            return fmt.Sprint(f1-f0,"/",g1-g0)
        }
        ib:=`<span style="display:inline-block">%</span>`
        abs:=`<div style="position:absolute;top:10px;left:10px">%</div>`
        png,svgimg,svg:=`<img src=a.png>`,`<img src=a.svg>`,`<svg width="40" height="20"><rect width="40" height="20" fill="red"/></svg>`
        in:=func(wrap, inner string) string { return strings.Replace(wrap,"%",`x`+inner,1) }
        check("replaced in atomic: a picture inside an inline-block is drawn after its text",pics(in(ib,png),in(`<div style="display:inline-block;width:100px">%</div>`,png),in(`<span style="display:inline-table">%</span>`,png)),"[512,0,2560,1280] [512,0,2560,1280] [512,0,2560,1280]")
        check("replaced in atomic: an SVG picture and an inline svg too",pics(in(ib,svgimg),in(ib,svg)),"[512,0,2560,1280] [512,0,2560,1280]")
        check("replaced in atomic: and on its second line, in a percentage of its width",pics(`<div style="width:100px">aaaa <span style="display:inline-block">bb<br>`+png+`</span></div>`,`<span style="display:inline-block;width:100px"><img src=a.png style="width:50%"></span>`),"[2076,1135,2560,1280] [0,0,3200,1600]")
        check("replaced in atomic: inside an inline-block in an inline-block, a float, a positioned box, a cell",pics(in(`<span style="display:inline-block"><span style="display:inline-block">%</span></span>`,png),in(`<div style="float:left"><span style="display:inline-block">%</span></div>`,png),in(`<div style="position:absolute;top:10px;left:10px"><span style="display:inline-block;padding:3px">%</span></div>`,png),`<table><tr><td><span style="display:inline-block">`+png+`</span></td></tr></table>`),"[512,0,2560,1280] [512,0,2560,1280] [1344,832,2560,1280] [192,192,2560,1280]")
        check("replaced in atomic: a checkbox inside an inline-block draws its box and mark",adds(ib,`<input type=checkbox checked>`)+" "+adds(`<span style="display:inline-table">%</span>`,`<input type=checkbox checked>`)+" "+adds(`<div>%</div>`,`<input type=checkbox checked>`),"2/0 2/0 2/0")
        check("replaced in atomic: a positioned box's form controls are drawn with no SVG in the document",adds(abs,`<button>bt</button>`)+" "+adds(abs,`<input value=ab>`)+" "+adds(`<div>%</div>`,`<button>bt</button>`)+" "+adds(`<div>%</div>`,`<input value=ab>`),"5/2 5/2 5/2 5/2")
        check("replaced in atomic: a flex or grid item picture is drawn once, where its container put it",pics(`<div style="display:flex;justify-content:center;width:200px">`+png+`</div>`,`<div style="display:grid;justify-items:end;width:200px">`+png+`</div>`,`<span style="display:inline-flex">`+png+`</span>`),"[5120,0,2560,1280] [10240,0,2560,1280] [0,0,2560,1280]")
        check("replaced in atomic: and a flex or grid item checkbox or button once",adds(`<div style="display:flex">%</div>`,`<input type=checkbox checked>`)+" "+adds(`<span style="display:inline-grid">%</span>`,`<input type=checkbox checked>`)+" "+adds(`<div style="display:flex">%</div>`,`<button>bt</button>`)+" "+adds(`<span style="display:inline-flex">%</span>`,`<button>bt</button>`),"2/0 2/0 5/2 5/2")
        check("replaced in atomic: a footnote's inline-block picture is drawn",pics(`<p>a<span style="float:footnote">n<span style="display:inline-block">m`+png+`</span></span></p>`),"[2333,24098,2560,1280]")
    }

    // D1224: a flex or grid container's children are its items. css-flexbox-1
    // 4 and css-grid-2 6: each in-flow child is one, blockified, and each
    // contiguous run of text is an anonymous block item, a run of white space
    // alone none. They were the container's own paragraph: `ab<img>` drew the
    // picture over the text, and `justify-content` moved neither. And an
    // inline-block in an auto table cell contributes its own min- and
    // max-content (css-sizing-3 5.2.1), not the width the narrow cell gave it
    // last round (CSS 2.1 10.3.9, 17.5.2.2). Glyphs `id@x,y`, pictures `Ix,y,w,h`,
    // in tape order; LU. `a` is 455, `b` 512, `x` 512, a line 1135 with its
    // baseline 913; a.png 40x20; a cell's padding and spacing put its text at
    // 192 and its baseline at 1105.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/i/"
        cfg.Resolver("https",func(u string) resources.Outcome { return resources.Outcome{Kind:resources.Found,Bytes:onePNG(40,20)} })
        g:=nomeapi.New(cfg)
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        ink:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=g.Expand(`<style>body{margin:0}</style>`+body);d.Resolve(g)
                pr:=g.Project(d,med);t:=port.NewCells();pr.DisplayList(g,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k),",",displaylist.DlGlyphY(t,a,k))) }
                    case displaylist.DlImage(): out=append(out,fmt.Sprint("I",displaylist.DlImageX(t,a),",",displaylist.DlImageY(t,a),",",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a)))
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("flex items: text beside a picture is its own item, before it",ink(`<div style="display:flex">ab<img src=a.png></div>`,`<div style="display:flex;flex-direction:column">ab<img src=a.png></div>`),"[I967,0,2560,1280 68@0,913 69@455,913] [I0,1135,2560,1280 68@0,913 69@455,913]")
        check("flex items: an inline child is blockified, and justify-content moves it and the text",ink(`<div style="display:flex;justify-content:flex-end;width:200px">ab</div>`,`<div style="display:flex;justify-content:flex-end;width:200px"><span>ab</span></div>`,`<div style="display:flex;justify-content:space-between;width:200px">ab <b>ab</b></div>`),"[68@11833,913 69@12288,913] [68@11833,913 69@12288,913] [68@11833,913 69@12288,913 68@0,913 69@455,913]")
        check("flex items: a run of white space alone is no item",ink("<div style=\"display:flex;justify-content:space-between;width:200px\">\n <b>ab</b>\n <i>ab</i>\n</div>","<div style=\"display:flex;gap:10px\"> <b>ab</b> <i>ab</i> </div>"),"[68@0,913 69@455,913 68@11833,913 69@12288,913] [68@0,913 69@455,913 68@1607,913 69@2062,913]")
        check("flex items: an anonymous item takes its container's align-items and justify-items",ink(`<div style="display:flex;flex-direction:column;align-items:center;width:200px">ab<img src=a.png></div>`,`<div style="display:grid;justify-items:end;width:200px">ab</div>`),"[I5120,1135,2560,1280 68@5916,913 69@6371,913] [68@11833,913 69@12288,913]")
        check("flex items: a grid puts each text run and child in its own cell",ink(`<div style="display:grid">ab <b>ab</b></div>`,`<div style="display:grid;grid-template-columns:100px 100px">ab<b>ab</b></div>`),"[68@0,2048 69@455,2048 68@0,913 69@455,913] [68@6400,913 69@6855,913 68@0,913 69@455,913]")
        check("cell inline-block: an inline-block in an auto cell takes its max-content",ink(`<table><tr><td><span style="display:inline-block">aa bb</span></td></tr></table>`,`<table><tr><td>x<span style="display:inline-block">aa bb</span></td><td>cc</td></tr></table>`),"[68@192,1105 68@647,1105 3@1102,1105 69@1358,1105 69@1870,1105] [91@192,1105 68@704,1105 68@1159,1105 3@1614,1105 69@1870,1105 69@2382,1105 70@3150,1105 70@3605,1105]")
        check("cell inline-block: nested, with its edges, and a float's too",ink(`<table><tr><td><span style="display:inline-block"><span style="display:inline-block;padding:0 2px">aa bb</span></span></td></tr></table>`,`<table><tr><td><span style="display:inline-block;margin-left:10px;padding:1px">aa bb</span> cc</td></tr></table>`,`<table><tr><td><div style="float:left">aa bb</div></td></tr></table>`),"[68@320,1105 68@775,1105 3@1230,1105 69@1486,1105 69@1998,1105] [68@896,1169 68@1351,1169 3@1806,1169 69@2062,1169 69@2574,1169 3@3150,1169 70@3406,1169 70@3861,1169] [68@192,1105 68@647,1105 3@1102,1105 69@1358,1105 69@1870,1105]")
        // 40px less two 2px spacings and two 1px paddings is 2176 LU, short of `aa bb`'s 2190.
        // 34px less spacing and padding is 1792 LU, short of `aa bb`'s 2190, so the inline-block
        // is 1792 wide and right-aligned at the cell's start, 192: its line measures the used width.
        check("cell inline-block: shrunk, it is as wide on its line as it is used",ink(`<table style="width:34px"><tr><td style="text-align:right"><span style="display:inline-block;text-align:left">aa bb</span></td></tr></table>`),"[68@192,1105 68@647,1105 69@192,2240 69@704,2240]")
        check("cell inline-block: a narrow cell still shrinks it to fit",ink(`<table style="width:40px"><tr><td><span style="display:inline-block">aa bb</span></td></tr></table>`,`<div style="width:30px"><span style="display:inline-block">aa bb cc</span></div>`),"[68@192,1105 68@647,1105 69@192,2240 69@704,2240] [68@0,913 68@455,913 69@0,2048 69@512,2048 70@0,3183 70@455,3183]")
    }

    // D1232 (CD2): `box-sizing` reads a SPECIFIED size (css-box-sizing-3 4.1);
    // an `auto` height is the content height with the padding and border
    // outside it (CSS 2.1 10.6.3, 17.5.3). The text pass wrote a paragraph's
    // line total into its auto block-size cell, and the border-box walk took
    // the edges off it: a one-line block with 12px padding drew its padding
    // only, three lines drew no padding. And a border-box percentage width
    // is a percentage of its own containing block (CSS 2.1 10.3), a grid area
    // here, not of the grid container it was frozen against before the grid
    // was sized. LU; fills x,y,w,h; a line 1135; the medium 400px.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        blue:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}p{margin:0}.b{background:blue}*{box-sizing:border-box}</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=-16776961 {continue}
                    p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                    for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                    out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("border-box auto height: a block keeps its vertical padding",blue(`<div class=b style="padding:12px 8px">x</div>`,`<div class=b style="padding:12px 8px">x<br>y<br>z</div>`,`<div class=b style="padding:12px 8px;box-sizing:content-box">x</div>`),"[0,0,25600,2671] [0,0,25600,4941] [0,0,25600,2671]")
        check("border-box auto height: and so do a cell, a float and an inline-block",blue(`<table style="border-spacing:0"><tr><td class=b style="padding:12px 8px">x</td></tr></table>`,`<div class=b style="float:left;padding:12px 8px">x</div>`,`<span class=b style="display:inline-block;padding:12px 8px">x</span>`),"[0,0,1536,2671] [0,0,1536,2671] [0,0,1536,2671]")
        check("border-box auto height: a specified height still includes it",blue(`<div class=b style="padding:12px 8px;height:50px">x</div>`,`<div class=b style="padding:12px 8px;min-height:50px">x</div>`),"[0,0,25600,3200] [0,0,25600,3200]")
        check("border-box percentage width: of its grid area, not the grid",blue(`<div style="display:grid;grid-template-columns:120px 1fr"><div style="padding:8px"><div class=b style="width:50%;height:5px"></div></div><div>m</div></div>`,`<div style="display:grid;grid-template-columns:120px 1fr"><div style="padding:8px"><div class=b style="width:50%;height:5px;padding:0 10px"></div></div><div>m</div></div>`),"[512,512,3328,320] [512,512,3328,320]")
        check("border-box percentage width: its edges off it, the content never below nought",blue(`<div style="width:200px"><div class=b style="width:50%;padding:0 10px;height:5px"></div></div>`,`<div style="width:200px"><div class=b style="width:5%;padding:0 10px;height:5px"></div></div>`,`<div style="width:200px"><div class=b style="width:calc(50% - 20px);padding:0 10px;height:5px"></div></div>`),"[0,0,6400,320] [0,0,1280,320] [0,0,5120,320]")
    }

    // D1233 (CD5): a bare zero is a <length> (css-values-4 6.1), so it is a
    // track breadth (css-grid-1 7.2.1) and `minmax(0, 1fr)` (7.2.4) -- every
    // utility framework's `grid-cols-N` -- is three equal columns that a long
    // word does not widen, where `1fr` is `minmax(auto, 1fr)` and does (12.7.1).
    // The zero was read as a <number>, refused, and with it the whole list:
    // one column. LU; fills x,y,w,h; a line 1135; the medium 400px; gap 8px.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        blue:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}.g>div{background:blue}</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=-16776961 {continue}
                    p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                    for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                    out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        long:=`<div>One</div><div>Two</div><div>Threeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee</div>`
        check("grid zero breadth: repeat(3, minmax(0, 1fr)) is three equal columns",blue(`<div class=g style="display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px">`+long+`</div>`,`<div class=g style="display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr) minmax(0,1fr);gap:8px">`+long+`</div>`),"[0,0,8192,1135 8704,0,8192,1135 17408,0,8192,1135] [0,0,8192,1135 8704,0,8192,1135 17408,0,8192,1135]")
        check("grid zero breadth: and a bare zero is a fixed track of nought",blue(`<div class=g style="display:grid;grid-template-columns:minmax(0,100px) 0 100px"><div>a</div><div>b</div><div>c</div></div>`,`<div class=g style="display:grid;grid-template-columns:0 1fr"><div>a</div><div>b</div></div>`),"[0,0,6400,1135 6400,0,0,1135 6400,0,6400,1135] [0,0,0,1135 0,0,25600,1135]")
        check("grid zero breadth: while 1fr's automatic minimum still holds the word",blue(`<div class=g style="display:grid;grid-template-columns:repeat(3,1fr);gap:8px">`+long+`</div>`),"[0,0,1707,1135 2219,0,1806,1135 4537,0,27869,1135]")
    }

    // D1234 (CD3): a percentage width is cyclic in an intrinsic contribution
    // (css-sizing-3 5.2.1c). A picture's resolves against nought for its
    // min-content contribution, so `img{width:100%}` in a `1fr` column or a
    // flex item does not hold the track or item at its natural width; a grid
    // item's percentage is of its grid area (css-grid-1 11.1), not of the
    // grid container; and an authored `min-width: 0` on a flex item is a
    // minimum of nought, not the automatic one (css-flexbox-1 4.5). Pictures
    // 400x200 (natural); `Ix,y,w,h` and blue fills, LU; the medium 400px.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/i/"
        cfg.Resolver("https",func(u string) resources.Outcome { return resources.Outcome{Kind:resources.Found,Bytes:onePNG(400,200)} })
        g:=nomeapi.New(cfg)
        med:=nomeapi.Medium{Inline:25600,FirstRoom:51200,NextRoom:51200,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        ink:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=g.Expand(`<!doctype html><style>body{margin:0}.b{background:blue}</style>`+body);d.Resolve(g)
                pr:=g.Project(d,med);var out []string
                for pg:=int32(0);pg<pr.Pages();pg++ {
                    t:=port.NewCells();pr.DisplayList(g,d,pg,t)
                    if pg>0 {out=append(out,fmt.Sprint("p",pg))}
                    for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                        switch displaylist.DlOp(t,a) {
                        case displaylist.DlImage(): out=append(out,fmt.Sprint("I",displaylist.DlImageX(t,a),",",displaylist.DlImageY(t,a),",",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a)))
                        case displaylist.DlFill():
                            if displaylist.DlFillColour(t,a)!=-16776961 {continue}
                            p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                            for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                            out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
                        }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        img:=`<img src=a.png style="width:100%;display:block">`
        check("percentage picture: three in 1fr columns share the row",ink(`<div style="display:grid;grid-template-columns:repeat(3,1fr);gap:8px">`+img+img+img+`</div>`),"[I0,0,8192,4096 I8704,0,8192,4096 I17408,0,8192,4096]")
        check("percentage picture: a flex item holding one takes its share, min-width 0 or auto",ink(`<div style="display:flex;gap:8px"><div style="flex:1;min-width:0"><img src=a.png style="width:100%"></div><div class=b style="flex:1;height:5px"></div></div>`,`<div style="display:flex;gap:8px"><div style="flex:1"><img src=a.png style="width:100%"></div><div class=b style="flex:1;height:5px"></div></div>`),"[13056,0,12544,320 I0,0,12544,6272] [13056,0,12544,320 I0,0,12544,6272]")
        check("percentage picture: a max-width one contributes nothing at its minimum either",ink(`<div style="display:grid;grid-template-columns:1fr 1fr"><img src=a.png style="max-width:100%;display:block"><div class=b style="height:5px"></div></div>`),"[12800,0,12800,320 I0,0,12800,6400]")
        // CD25, css-sizing-3 5.2.1c and CSS 2.1 10.2/10.3.9: a percentage picture
        // under a shrink-to-fit box contributes as `auto` (its natural 400px) to
        // the box's size, and once the box's size is decided resolves against
        // it. In a 100px block, an inline-block, a float and an auto table cell
        // shrink to 100px, so `width:100%` and `max-width:100%` draw it 100px
        // by 50px (6400x3200 LU); with room, an inline-block is 400px and a
        // `width:50%` picture in it 200px by 100px.
        check("CD25: a percentage picture in a shrunk inline-block is of its width",ink(`<div style="width:100px"><span style="display:inline-block"><img src=a.png style="width:100%"></span></div>`,`<div style="width:100px"><span style="display:inline-block"><img src=a.png style="max-width:100%"></span></div>`),"[I0,0,6400,3200] [I0,0,6400,3200]")
        check("CD25: and in a float",ink(`<div style="width:100px"><div style="float:left"><img src=a.png style="width:100%"></div></div>`),"[I0,0,6400,3200]")
        check("CD25: and in an auto table cell",ink(`<table style="width:100px;border-spacing:0"><tr><td style="padding:0"><img src=a.png style="width:100%"></td></tr></table>`),"[I0,0,6400,3200]")
        check("CD25: a half-width picture in an inline-block with room is half its natural width",ink(`<span style="display:inline-block"><img src=a.png style="width:50%"></span>`),"[I0,0,12800,6400]")
        check("grid item percentage: of its area, not of the grid",ink(`<div style="display:grid;grid-template-columns:100px 100px"><div class=b style="width:50%;height:5px"></div><div class=b style="height:5px"></div></div>`),"[0,0,3200,320 6400,0,6400,320]")
        long:=`<div class=b style="flex:1;height:5px;%s">Loooooooooooooooooooooooooooooooooong</div><div class=b style="flex:1;height:5px"></div>`
        check("flex min-width: an authored nought is no automatic minimum",ink(`<div style="display:flex;width:100px">`+fmt.Sprintf(long,"min-width:0")+`</div>`,`<div style="display:flex;width:100px">`+fmt.Sprintf(long,"")+`</div>`),"[0,0,3200,320 3200,0,3200,320] [0,0,19058,320 19058,0,0,320]")
    }

    // D1235 (CD4): a ::before or ::after box is its pseudo-element's, with
    // that pseudo-element's style (CSS 2.1 12.1, css-pseudo-4 2), and an empty
    // string generates one (css-content-3 1: only `none`/`normal` do not).
    // The box was anonymous to layout and paint: no width, height, border,
    // background, `clear` or font of its own, so the clearfix collapsed and
    // every drawn rule vanished. Blue and red fills `x,y,w,h` and glyphs
    // `id@x,y`, LU; the medium 400px; default 16px serif, a line 1135.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        ink:=func(css string, bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}p{margin:0}`+css+`</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlFill():
                        c:=displaylist.DlFillColour(t,a)
                        if c!=-16776961 && c!=-65536 {continue}
                        p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                        for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                        name:="B";if c==-65536 {name="R"}
                        out=append(out,fmt.Sprint(name,x0,",",y0,",",x1-x0,",",y1-y0))
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k),",",displaylist.DlGlyphY(t,a,k))) }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("pseudo-element box: content \"\" clears its floats (the clearfix)",ink(`.cf{background:blue}.cf::after{content:"";display:table;clear:both}.l{float:left;width:100px;height:40px;background:red}`,`<div class=cf><div class=l></div></div>`,`<div class=cf><div class=l></div>a</div>`),"[B0,0,25600,2560 R0,0,6400,2560] [B0,0,25600,2560 R0,0,6400,2560 68@6400,913]")
        check("pseudo-element box: an empty inline-block rule and an empty block are drawn",ink(`.x::before{content:"";display:inline-block;width:60px;height:3px;background:blue}.y::before{content:"";display:block;height:10px;background:red}`,`<p class=x>a</p>`,`<p class=y>a</p>`),"[B0,721,3840,192 68@3840,913] [R0,0,25600,640 68@0,1553]")
        check("pseudo-element box: its own font size, background and padding",ink(`.z::before{content:"b";font-size:32px;background:blue;padding:0 4px}`,`<p class=z>a</p>`),"[B0,0,1536,2268 69@256,1825 68@1536,1825]")
        check("pseudo-element box: none, normal and no content still make none",ink(`.n::before{content:none;display:block;height:10px;background:blue}.m::after{display:block;height:10px;background:blue}.o::before{content:normal;display:block;height:10px;background:red}`,`<p class=n>a</p>`,`<p class=m>a</p>`,`<p class=o>a</p>`),"[68@0,913] [68@0,913] [68@0,913]")
        // D1241: a wrapper made after the computed table's first fill has
        // rows the style-sharing index had not seen; it read as row-less and
        // shared the style of a row-less `span` before it.
        check("pseudo-element box: after a span with no style rows it keeps its own",ink(`.d::after{content:"b";background:blue}`,`<div class=d><span>a</span></div>`,`<div class=d>a<span>a</span></div>`,`<div class=d>a<i>a</i>a</div>`),"[68@0,913 B455,0,512,1135 69@455,913] [68@0,913 68@455,913 B910,0,512,1135 69@910,913] [68@0,913 68@455,913 68@910,913 B1365,0,512,1135 69@1365,913]")
        check("pseudo-element box: a counter in it takes its style too",ink(`ol{list-style:none;margin:0;padding:0;counter-reset:i}li{counter-increment:i}li::before{content:counter(i) ".";background:blue;font-size:32px}`,`<ol><li>a</li></ol>`),"[B0,0,1536,2268 20@0,1825 17@1024,1825 68@1536,1825]")
    }

    // D1236: an absolutely positioned box's percentage width is of its
    // containing block (CSS 2.1 10.2, 10.3.7). The positioning ladder read the
    // size cell, which says `auto` for a percentage, and shrank the box to
    // fit; a border-box one escaped only while it was frozen as a length,
    // which D1232 stopped. Red fills `x,y,w,h` in LU; the containing block
    // 400x100px; padding 10px each side.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        red:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}.p{position:relative;width:400px;height:100px}.r{position:absolute;top:0;height:50%;background:red;padding:0 10px}</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    if displaylist.DlOp(t,a)!=displaylist.DlFill() || displaylist.DlFillColour(t,a)!=-65536 {continue}
                    p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                    for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                    out=append(out,fmt.Sprint(x0,",",y0,",",x1-x0,",",y1-y0))
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("abspos percentage width: of its containing block, content-box and border-box",red(`<div class=p><div class=r style="left:0;width:50%">a</div></div>`,`<div class=p><div class=r style="left:0;width:50%;box-sizing:border-box">a</div></div>`,`<div class=p><div class=r style="right:0;width:50%">a</div></div>`),"[0,0,14080,3200] [0,0,12800,3200] [11520,0,14080,3200]")
        check("abspos percentage width: auto still shrinks and a length is its own",red(`<div class=p><div class=r style="left:0">a</div></div>`,`<div class=p><div class=r style="left:0;width:100px">a</div></div>`),"[0,0,1735,3200] [0,0,7680,3200]")
    }

    // D1237 (CD9): HTML 15.3.8's prose rule -- a `th` whose parent's computed
    // `text-align` is its initial value is centred, by a UA rule an author's
    // `text-align` on the `th` overrides; otherwise the `th` inherits. The
    // rule is prose, so `uasheet.py` never extracted it and every header
    // cell started. Glyph x of each `a` (`id@x`), LU; a 400px table with no
    // spacing, so a cell's content box is 1px (64) in and 398px (25472)
    // wide; `a` advances 455, so centred is 64+(25472-455)/2 = 12572 and
    // end is 64+25472-455 = 25081.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        xs:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}table{width:400px;border-spacing:0}</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k))) }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("th centre: by default, and a block inside it, but not a td",xs(`<table><tr><th>a</th></tr></table>`,`<table><tr><th><div>a</div></th></tr></table>`,`<table><tr><td>a</td></tr></table>`),"[68@12572] [68@12572] [68@64]")
        check("th centre: a parent whose text-align is its initial value, even declared",xs(`<table><tr style="text-align:start"><th>a</th></tr></table>`,`<table style="text-align:start"><tr><th>a</th></tr></table>`),"[68@12572] [68@12572]")
        check("th centre: a parent's other text-align is inherited, and the author's wins",xs(`<table><tr style="text-align:left"><th>a</th></tr></table>`,`<table style="text-align:right"><tr><th>a</th></tr></table>`,`<table><tr><th style="text-align:start">a</th></tr></table>`,`<table><tr><th style="text-align:inherit">a</th></tr></table>`,`<table><tr style="text-align:end"><th>a</th></tr></table>`),"[68@64] [68@25081] [68@64] [68@64] [68@25081]")
        // D1250 (CD27): HTML 15.3.8's prose hints -- thead, tbody, tfoot, tr,
        // td and th with `align=left|right|center|middle|justify` (ASCII
        // case-insensitive) take that `text-align` as a presentational hint
        // (author origin, zero specificity). Same arithmetic as above: start
        // 64, centre 12572, end 25081. A one-line `justify` cell is at the
        // start (its last line), which on a `th` is not the UA centre.
        check("CD27: td align=right, center, MIDDLE",xs(`<table><tr><td align=right>a</td></tr></table>`,`<table><tr><td align=center>a</td></tr></table>`,`<table><tr><td align=MIDDLE>a</td></tr></table>`),"[68@25081] [68@12572] [68@12572]")
        check("CD27: th align=left and justify are not centred",xs(`<table><tr><th align=left>a</th></tr></table>`,`<table><tr><th align=justify>a</th></tr></table>`),"[68@64] [68@64]")
        check("CD27: a row's and a body's align is inherited by their cells",xs(`<table><tr align=right><td>a</td></tr></table>`,`<table><tbody align=right><tr><th>a</th></tr></tbody></table>`),"[68@25081] [68@25081]")
        check("CD27: an author's text-align wins, and another value is no hint",xs(`<table><tr><td align=right style="text-align:left">a</td></tr></table>`,`<table><tr><td align=top>a</td></tr></table>`,`<table><tr><th align=top>a</th></tr></table>`),"[68@64] [68@64] [68@12572]")
    }
    // D1238 (CD6): an atomic inline's advance in its line is its margin box
    // at its used width (CSS 2.1 10.3.10 and 10.4: shrink-to-fit, then
    // `min-width`/`max-width`); the box drew at its minimum while its line
    // advanced by the shrunk width alone. A float is the same width. Red fills
    // `x,y,w,h` and glyphs `id@x`, LU; the medium 400px; 16px serif, `a` 455.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        ink:=func(css string, bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}p{margin:0}.r{background:red}`+css+`</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlFill():
                        if displaylist.DlFillColour(t,a)!=-65536 {continue}
                        p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                        for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                        out=append(out,fmt.Sprint("R",x0,",",y0,",",x1-x0,",",y1-y0))
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k))) }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("atomic advance: min-width, right-aligned after text",ink(`.w{width:300px;text-align:right}.i{display:inline-block;min-width:120px;padding:0 8px}`,`<p class=w>a<span class="i r">a</span></p>`,`<p class=w>a<span class="i r" style="box-sizing:border-box">a</span></p>`),"[68@10041 R10496,0,8704,1135 68@18233] [68@11065 R11520,0,7680,1135 68@18233]")
        check("atomic advance: max-width and a margin, then text",ink(`.i{display:inline-block;max-width:20px;padding:0 8px;margin:0 4px}`,`<p><span class="i r">aaaaaa</span>a</p>`,`<p><span class="i r" style="min-width:100px">a</span>a</p>`),"[R256,0,2304,1135 68@768 68@1223 68@1678 68@2133 68@2588 68@3043 68@2816] [R256,0,7424,1135 68@768 68@7936]")
        check("atomic advance: a float's min-width and max-width hold the text beside it",ink(`.f{float:left;padding:0 8px}`,`<p><span class="f r" style="min-width:100px">a</span>a</p>`,`<p><span class="f r" style="max-width:20px">aaaaaa</span>a</p>`),"[R0,0,7424,1135 68@512 68@7424] [R0,0,2304,1135 68@512 68@967 68@1422 68@1877 68@2332 68@2787 68@2304]")
        // D1239: CSS Color 4 6.3's deprecated system colours are valid
        // (each maps to a 6.2 one); HTML's `fieldset{border:groove 2px
        // ThreeDFace}` was dropped whole, so a legend sat 2px out and no
        // fieldset had a border. Default fieldset: border 2px (128) and
        // padding 0.75em (768), legend padding 2px (128).
        check("deprecated system colour: a fieldset has its UA border, so its legend sits inside it",ink(`fieldset{margin:0}.z{padding:0;border:0}`,`<fieldset class=z><legend class=r>a</legend></fieldset>`,`<fieldset class=z><legend class=r style="padding:0 10px">a</legend></fieldset>`,`<fieldset><legend class=r>a</legend></fieldset>`,`<fieldset style="width:300px"><legend class=r>a</legend><select><option>aa</option></select></fieldset>`),"[R0,0,711,1135 68@128] [R0,0,1735,1135 68@640] [R896,0,711,1135 68@1024] [R896,0,711,1135 68@1024 68@1344 68@1818]")
        check("deprecated system colour: a border in one, and the colour itself",ink(`.k{border-left:10px solid ThreeDFace}.w{color:windowtext;background:red}`,`<p class=k>a</p>`,`<p class=w style="border-left:10px solid buttonhighlight">a</p>`),"[68@640] [R0,0,25600,1135 68@640]")
    }

    // D1252-D1254: P8.9 CD16, CD17 and CD26. Red fills `Rx,y,w,h` and glyphs
    // `id@x,baseline`, LU, the medium 400px, 16px serif: a line 1135, `a` 455.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        inkxy:=func(css string, bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}p{margin:0}.r{background:red}.i{display:inline-block}`+css+`</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlFill():
                        if displaylist.DlFillColour(t,a)!=-65536 {continue}
                        p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                        for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                        out=append(out,fmt.Sprint("R",x0,",",y0,",",x1-x0,",",y1-y0))
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k),",",displaylist.DlGlyphY(t,a,k))) }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        // CD16, CSS 2.1 10.8.1: an inline-block's margin box is its height
        // on the line, also in the anonymous block between two blocks
        // (`<p>z</p><span>…</span><p>`), whose line was broken before the
        // inline-block had metrics and stayed a strut, 1135, high. 20px
        // above and 40px below a 1135 line: the second `p` starts at
        // 1135 + 1280 + 1135 + 2560 = 6110, also inside an `em`; an 80px-high one, 1135 + 5120
        // = 6255 (its baseline is its own line's, 913 down). The same box
        // without a block sibling (the control) was always right.
        check("CD16: an inline-block's vertical margins make its line in an anonymous block",inkxy(``,`<p>z</p><em><span class="i" style="margin:20px 0 40px">a</span></em><p class=r>b</p>`,`<p>z</p><span class="i" style="margin:20px 0 40px">a</span><p class=r>b</p>`,`<div><span class="i" style="margin:20px 0 40px">a</span></div><p class=r>b</p>`),"[R0,6110,25600,1135 93@0,913 69@0,7023 68@0,3328] [R0,6110,25600,1135 93@0,913 69@0,7023 68@0,3328] [R0,4975,25600,1135 68@0,2193 69@0,5888]")
        check("CD16: so does its height",inkxy(``,`<p>z</p><span class="i" style="height:80px">a</span><p class=r>b</p>`),"[R0,6255,25600,1135 93@0,913 69@0,7168 68@0,2048]")
        // And an absolutely positioned box takes no room on its line (CSS
        // 2.1 9.6, 10.8): its 50px made the line 50px tall, which the
        // box-number walk had hidden in an anonymous block; `b` is one
        // 1135 line down.
        check("CD16: an absolutely positioned box takes no room on its line",inkxy(``,`<div><a style="position:absolute;width:20px;height:50px">x</a>q</div><p class=r>b</p>`),"[R0,1135,25600,1135 84@0,913 69@0,2048 91@0,913]")
        // CD17, CSS 2.1 10.3.9 and 10.6.6: an inline-block's `auto` margins
        // are 0, so `margin:0 auto` centres it by `text-align` like
        // `margin:0` ((25600-455)/2, floored), and `margin:10px auto` is 640 down.
        check("CD17: an inline-block's auto margins are nought",inkxy(`.c{text-align:center}`,`<div class=c><span class="i r" style="margin:0 auto">a</span></div>`,`<div class=c><span class="i r" style="margin:10px auto">a</span></div>`,`<div class=c><span class="i r" style="margin:0">a</span></div>`),"[R12572,0,455,1135 68@12572,913] [R12572,640,455,1135 68@12572,1553] [R12572,0,455,1135 68@12572,913]")
        // CD26, CSS Lists 3 3.5 and CSS 2.1 12.5.1: an outside marker is
        // placed against the list item's first line box, which in
        // `<li><p>` is the `p`'s -- one line, the bullet and its space hung
        // left of the text at 2560 (40px), ending there -- and down a `div`
        // to the first `p`. A
        // nested list item keeps its own line (the control, unchanged).
        mk:=func(s string) string { f:=strings.Fields(strings.Trim(s,"[]")); var ys []string; for _,g:=range f { ys=append(ys,g[strings.Index(g,",")+1:]) }; return strings.Join(ys," ") }
        check("CD26: <li><p> puts its marker on the p's first line",inkxy(`ul{margin:0}`,`<ul><li><p>a</p></li></ul>`)+" / "+mk(inkxy(`ul{margin:0}`,`<ul><li><div><p>a</p><p>b</p></div></li></ul>`)),"[68@2560,913 135@1945,913 3@2304,913] / 913 2048 913 913")
        check("CD26: a nested list item keeps the outer marker's line",mk(inkxy(`ul{margin:0}`,`<ul><li><ul><li>a</li></ul></li></ul>`)),"2048 2048 2048 913")
    }

    // D1240 (CD8): an absolutely positioned box's auto size between two
    // insets is the rest of its containing block (CSS 2.1 10.3.7 rule 5,
    // 10.6.4 rule 5), and with one inset it shrinks to fit what is left
    // (rules 1 and 3). The ladder solved the width, but the text pass had
    // broken the box's lines at the parent's width, and the block axis read
    // the line total the text pass writes into an auto height as a height.
    // Red fills `x,y,w,h` and glyphs `id@x,y`, LU; the containing block
    // 400x200px; 16px serif, `a` 455, a line 1135.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        ink:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}.cb{position:relative;width:400px;height:200px}.r{position:absolute;background:red}</style><div class=cb>`+body+`</div>`);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlFill():
                        if displaylist.DlFillColour(t,a)!=-65536 {continue}
                        p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                        for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                        out=append(out,fmt.Sprint("R",x0,",",y0,",",x1-x0,",",y1-y0))
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { if displaylist.DlGlyphId(t,a,k)!=3 {out=append(out,fmt.Sprint(displaylist.DlGlyphX(t,a,k),",",displaylist.DlGlyphY(t,a,k)))} }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        w:=`aaaa aaaa aaaa aaaa aaaa aaaa`
        check("abspos insets: left and right give the width and its lines",ink(`<div class=r style="left:10px;right:200px;top:0">`+w+`</div>`,`<div class=r style="left:10px;right:200px;top:0;padding:0 5px">`+w+`</div>`),"[R640,0,12160,2270 640,913 1095,913 1550,913 2005,913 2716,913 3171,913 3626,913 4081,913 4792,913 5247,913 5702,913 6157,913 6868,913 7323,913 7778,913 8233,913 8944,913 9399,913 9854,913 10309,913 640,2048 1095,2048 1550,2048 2005,2048] [R640,0,12160,2270 960,913 1415,913 1870,913 2325,913 3036,913 3491,913 3946,913 4401,913 5112,913 5567,913 6022,913 6477,913 7188,913 7643,913 8098,913 8553,913 9264,913 9719,913 10174,913 10629,913 960,2048 1415,2048 1870,2048 2325,2048]")
        check("abspos insets: one inset shrinks to what is left",ink(`<div class=r style="right:300px;top:0">`+w+`</div>`,`<div class=r style="left:300px;top:0">`+w+`</div>`),"[R0,0,6400,2270 0,913 455,913 910,913 1365,913 2076,913 2531,913 2986,913 3441,913 4152,913 4607,913 5062,913 5517,913 0,2048 455,2048 910,2048 1365,2048 2076,2048 2531,2048 2986,2048 3441,2048 4152,2048 4607,2048 5062,2048 5517,2048] [R19200,0,6400,2270 19200,913 19655,913 20110,913 20565,913 21276,913 21731,913 22186,913 22641,913 23352,913 23807,913 24262,913 24717,913 19200,2048 19655,2048 20110,2048 20565,2048 21276,2048 21731,2048 22186,2048 22641,2048 23352,2048 23807,2048 24262,2048 24717,2048]")
        check("abspos insets: top and bottom give the height",ink(`<div class=r style="left:0;width:100px;top:100px;bottom:10px">a</div>`,`<div class=r style="left:0;width:100px;top:100px;bottom:10px"><p style="margin:0">a</p></div>`,`<div class=r style="left:0;width:100px;top:50%;bottom:0">a</div>`),"[R0,6400,6400,5760 0,7313] [R0,6400,6400,5760 0,7313] [R0,6400,6400,6400 0,7313]")
        check("abspos insets: an auto width or height without both insets is the content's",ink(`<div class=r style="left:10px;top:0">aa</div>`,`<div class=r style="left:0;width:100px;top:100px">a</div>`),"[R640,0,910,1135 640,913 1095,913] [R0,6400,6400,1135 0,7313]")
    }

    // D1241 (CD7): a ::before or ::after box with `position: absolute` or
    // `float` is blockified (CSS 2.1 9.7) like an element's: its inner
    // display becomes `flow-root`, so it is an atomic whose text is its own
    // and its placeholder holds no room in the line. Its `display: inline`
    // stayed a plain inline box, and its text vanished. Red fills `x,y,w,h`
    // and glyphs `id@x,y`, LU; the containing block 400x100px.
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        ink:=func(css string, bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}.c{position:relative;width:400px;height:100px}`+css+`</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlFill():
                        if displaylist.DlFillColour(t,a)!=-65536 {continue}
                        p:=displaylist.DlFillPathAt(t,a);x0,y0:=port.CellsAt(t,p+2),port.CellsAt(t,p+3);x1,y1:=x0,y0
                        for k:=int32(1);k<4;k++ {x,y:=port.CellsAt(t,p+2+k*2),port.CellsAt(t,p+3+k*2);if x<x0 {x0=x};if y<y0 {y0=y};if x>x1 {x1=x};if y>y1 {y1=y}}
                        out=append(out,fmt.Sprint("R",x0,",",y0,",",x1-x0,",",y1-y0))
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k),",",displaylist.DlGlyphY(t,a,k))) }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("pseudo out of flow: an absolutely positioned ::after with text",ink(`.c::after{content:"b";position:absolute;top:4px;right:4px;background:red}`,`<div class=c>a</div>`,`<div class=c>a<span>a</span></div>`),"[68@0,913 R24832,256,512,1135 69@24832,1169] [68@0,913 68@455,913 R24832,256,512,1135 69@24832,1169]")
        check("pseudo out of flow: a floated ::before with text",ink(`.c::before{content:"b";float:right;background:red}`,`<div class=c>a</div>`),"[R25088,0,512,1135 69@25088,913 68@0,913]")
        check("pseudo out of flow: an empty sized one still draws, and an inline one stays inline",ink(`.c::before{content:"";position:absolute;left:4px;top:4px;width:8px;height:8px;background:red}.d::after{content:"b";background:red}`,`<div class=c>a</div>`,`<div class=d>a</div>`),"[68@0,913 R256,256,512,512] [68@0,913 R455,0,512,1135 69@455,913]")
    }

    // D1243 (CD10): an outside marker hangs beside the first line box of
    // its list item (CSS Lists 3 3.5, CSS 2.1 12.5.1). With a block child
    // after the item's text -- a nested list -- the text is wrapped in an
    // anonymous block and the marker, left the item's own child, took a line
    // of its own above it. Glyphs `id@x,y`, LU; 16px serif, a line 1135; a
    // list's padding 40px (2560).
    {
        e:=nomeapi.New(nomeapi.NewConfig())
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        gl:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=e.Expand(`<!doctype html><style>body{margin:0}ol,ul{margin:0}</style>`+body);d.Resolve(e)
                pr:=e.Project(d,med);t:=port.NewCells();pr.DisplayList(e,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k),",",displaylist.DlGlyphY(t,a,k))) }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("nested list marker: on the item's first line, before a nested list",gl(`<ol><li>a<ol><li>b</li></ol></li></ol>`,`<ul><li>a<ul><li>b</li></ul></li></ul>`),"[69@5120,2048 20@4096,2048 17@4608,2048 3@4864,2048 20@1536,913 17@2048,913 3@2304,913 68@2560,913] [69@5120,2048 404@4501,2048 3@4864,2048 135@1945,913 3@2304,913 68@2560,913]")
        check("nested list marker: before a div, and a plain item unchanged",gl(`<ol><li>a<div>b</div></li></ol>`,`<ol><li>a</li></ol>`),"[69@2560,2048 20@1536,913 17@2048,913 3@2304,913 68@2560,913] [68@2560,913 20@1536,913 17@2048,913 3@2304,913]")
    }

    // D1225: a floated picture with no line box after it is drawn. Inline
    // content that is only floats makes no line (CSS 2.1 9.4.2), so the
    // float's anchor is line -1 and `bl-layout`'s walk over the lines a
    // fragment takes never laid it out: `<div><img style="float:right"></div>`,
    // a header's logo, drew nothing. 9.5.1 puts it at the content's top.
    // LU; a.png 40x20 (2560x1280); the medium 400px (25600) wide, so a right
    // float's x is 23040; a line 1135 with its baseline 913; a cell's
    // padding and spacing put its content at 192. Pictures `Ix,y,w,h`, glyphs
    // `id@x,y` (`a` 68, `b` 69), in tape order: floats paint before the
    // inline content (CSS 2.1 Appendix E, step 5 before 7).
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/i/"
        cfg.Resolver("https",func(u string) resources.Outcome { return resources.Outcome{Kind:resources.Found,Bytes:onePNG(40,20)} })
        g:=nomeapi.New(cfg)
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        ink:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=g.Expand(`<style>body{margin:0}</style>`+body);d.Resolve(g)
                pr:=g.Project(d,med);t:=port.NewCells();pr.DisplayList(g,d,0,t);var out []string
                for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                    switch displaylist.DlOp(t,a) {
                    case displaylist.DlGlyphs(), 29:
                        for k:=int32(0);k<displaylist.DlGlyphCount(t,a);k++ { out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,k),"@",displaylist.DlGlyphX(t,a,k),",",displaylist.DlGlyphY(t,a,k))) }
                    case displaylist.DlImage(): out=append(out,fmt.Sprint("I",displaylist.DlImageX(t,a),",",displaylist.DlImageY(t,a),",",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a)))
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        fl,fr:=`<img style="float:left" src=a.png>`,`<img style="float:right" src=a.png>`
        check("floated picture: alone in its block it is drawn, right, left or inside an inline",ink(`<div>`+fr+`</div>`,fl,`<div><span>`+fr+`</span></div>`),"[I23040,0,2560,1280] [I0,0,2560,1280] [I23040,0,2560,1280]")
        check("floated picture: the last child after a block, and in an empty block after text",ink(`<div><p style="margin:0">ab</p>`+fl+`</div>`,`<div>ab</div><div>`+fr+`</div>`),"[I0,1135,2560,1280 68@0,913 69@455,913] [I23040,1135,2560,1280 68@0,913 69@455,913]")
        check("floated picture: two beside each other, and below when they do not fit",ink(`<div>`+fl+fl+`</div>`,`<div style="width:100px"><img style="float:left;width:80px" src=a.png><img style="float:left;width:80px" src=a.png></div>`),"[I0,0,2560,1280 I2560,0,2560,1280] [I0,0,5120,2560 I0,2560,5120,2560]")
        check("floated picture: a floated inline-block holding one, and a floated inline svg",ink(`<div><span style="float:left;display:inline-block"><img src=a.png></span></div>`,`<div><svg style="float:right" width=40 height=20><rect width=40 height=20 fill=red /></svg></div>`),"[I0,0,2560,1280] [I23040,0,2560,1280]")
        check("floated picture: in a table cell and a flex item, and a cell or flow root holds it",ink(`<table><tr><td>`+fl+`</td></tr></table><div>ab</div>`,`<div style="display:flex"><div style="width:200px">`+fr+`</div></div>`,`<div style="overflow:hidden">`+fl+`</div><div>ab</div>`),"[I192,192,2560,1280 68@0,2577 69@455,2577] [I10240,0,2560,1280] [I0,0,2560,1280 68@0,2193 69@455,2193]")
        // The medium is 400px tall: 390px of block leave 10px, short of the
        // 30px picture, so it is deferred to the next page's top (b-lite) with
        // the text it is anchored before, as when text follows it.
        paged:=func(bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=g.Expand(`<style>body{margin:0}</style>`+body);d.Resolve(g);pr:=g.Project(d,med);var out []string
                for pg:=int32(0);pg<pr.Pages();pg++ {
                    t:=port.NewCells();pr.DisplayList(g,d,pg,t);out=append(out,fmt.Sprint("p",pg))
                    for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) { if displaylist.DlOp(t,a)==displaylist.DlImage() { out=append(out,fmt.Sprint("I",displaylist.DlImageX(t,a),",",displaylist.DlImageY(t,a),",",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a))) } }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        check("floated picture: one that does not fit its page goes to the next",paged(`<div style="height:390px"></div><div><img style="float:left;height:30px" src=a.png></div>`,`<div style="height:390px"></div><div><img style="float:left;height:30px" src=a.png>x</div>`),"[p0 p1 I0,0,3840,1920] [p0 p1 I0,0,3840,1920]")
        check("floated picture: and the next block's text wraps it",ink(`<div>`+fl+`</div><div>ab</div>`),"[I0,0,2560,1280 68@2560,913 69@3015,913]")
    }

    // D1225: viewport units in paged media are the first page's page area.
    // css-values-4 6.1.2: relative to the initial containing block, "the page
    // area (for paged media)"; css-page-3 3: the first page's page area is
    // that block, so one value on every page. They were the config's 800x600
    // viewport (NewConfig's), whatever the medium. `@page`'s own `size` and
    // margins resolve theirs against the medium's box, the UA default page.
    // Chrome 156 prints the same (docs/research/paged-viewport.md). The
    // medium is 400x400px (25600 LU); a line is 1135 with its baseline 913,
    // so a block `h` tall puts the next line's `a` (68) at y h+913, in the
    // page area's frame. a.png is 40x20; pictures on one line sit on its
    // baseline. `pN:` a page, `id@x,y` a glyph, `Ix,y,w,h` a picture.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/i/"
        cfg.Resolver("https",func(u string) resources.Outcome { return resources.Outcome{Kind:resources.Found,Bytes:onePNG(40,20)} })
        g:=nomeapi.New(cfg)
        med:=nomeapi.Medium{Inline:25600,FirstRoom:25600,NextRoom:25600,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        on:=func(m nomeapi.Medium, bodies ...string) string {
            var all []string
            for _,body:=range bodies {
                d:=g.Expand(`<style>body{margin:0}</style>`+body);d.Resolve(g);pr:=g.Project(d,m);var out []string
                for pg:=int32(0);pg<pr.Pages();pg++ {
                    t:=port.NewCells();pr.DisplayList(g,d,pg,t);out=append(out,fmt.Sprint("p",pg,":"))
                    for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {
                        switch displaylist.DlOp(t,a) {
                        case displaylist.DlGlyphs(), 29: out=append(out,fmt.Sprint(displaylist.DlGlyphId(t,a,0),"@",displaylist.DlGlyphX(t,a,0),",",displaylist.DlGlyphY(t,a,0)))
                        case displaylist.DlImage(): out=append(out,fmt.Sprint("I",displaylist.DlImageX(t,a),",",displaylist.DlImageY(t,a),",",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a)))
                        }
                    }
                }
                all=append(all,"["+strings.Join(out," ")+"]")
            }
            return strings.Join(all," ")
        }
        at:=func(bodies ...string) string { return on(med,bodies...) }
        check("page viewport: vh and vw are the page area's, not the config's 800x600",at(`<div style="height:50vh"></div><div>ab</div>`,`<img src=a.png style="width:50vw;height:10vh">`),"[p0: 68@0,13713 69@455,13713] [p0: I0,0,12800,2560]")
        check("page viewport: @page margins shrink it",at(`<style>@page{margin:50px}</style><div style="height:50vh"></div><div>ab</div>`,`<style>@page{margin:50px 100px}</style><img src=a.png style="width:50vw;height:10vh">`),"[p0: 68@0,10513 69@455,10513] [p0: I0,0,6400,1920]")
        check("page viewport: the first page's area, on every page",at(`<style>@page{margin:50px} @page :first{margin-top:100px}</style><div style="height:50vh"></div><div>ab</div><div style="break-before:page;height:50vh"></div><div>cd</div>`),"[p0: 68@0,8913 69@455,8913 p1: 70@0,8913 71@455,8913]")
        check("page viewport: svh, lvh, dvh, vi, vb, vmin and vmax are the same viewport",at(`<style>@page{margin:0 100px}</style><img src=a.png style="width:50vmin;height:25vmax"><img src=a.png style="width:10vi;height:10vb"><img src=a.png style="width:10svw;height:10lvh"><img src=a.png style="width:10dvw;height:10dvh">`),"[p0: I0,0,6400,6400 I6400,3840,1280,2560 I7680,3840,1280,2560 I8960,3840,1280,2560]")
        // A 400px-wide vertical medium is 400px TALL: its inline extent.
        // `@page`'s own lengths: 10vw margins of the 400px medium leave a 320px
        // area (10240 for 50vw); a 50vw x 50vh page is 200px square.
        check("page viewport: @page size and margins resolve against the medium",at(`<style>@page{margin:0 10vw}</style><img src=a.png style="width:50vw;height:10px">`,`<style>@page{size:50vw 50vh;margin:0}</style><img src=a.png style="width:100vw;height:100vh">`),"[p0: I0,273,10240,640] [p0: I0,0,12800,12800]")
        // A named first page (named pages take effect beside a footnote today):
        // its 100px left margin leaves 300px, unlike the default page's 400px
        // the host first filled against -- `pj-viewport`'s second fill.
        check("page viewport: a named first page's area",at(`<style>@page cover{margin:0 0 0 100px}</style><div style="page:cover"><img src=a.png style="width:100vw;height:10px"></div><div>x<span style="float:footnote">n</span></div>`),"[p0: I0,273,19200,640 p1: 91@0,1032 20@512,684 20@0,25378 17@512,25378 3@768,25378 81@1024,25378]")
        // The picture's size only (its line's x is the vertical page's business).
        vert:=strings.Split(on(nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmVerticalRl(),Dir:wm.WmLtr()},`<img src=a.png style="width:50vw;height:50vh">`),",")
        check("page viewport: a vertical medium's inline extent is its height",strings.Join(vert[len(vert)-2:],","),"6400,12800]")
        // D1226: the viewport is kin's arena (`vp-set`), and the hosts only
        // carry it. Used lengths filled before any projection (here by the
        // box tree) are filled again when the guess moves them; a projection
        // emitted after another on a 200px medium paints at its own 400px area
        // (`pj-use-viewport`); and the float shapes `pj-project` reads are the
        // settled viewport's, after a named first page moved it: 25vw of the
        // 300px area is 75px, so a 200px float's `inset(0 25vw 0 0)` shape is
        // 125px wide and the text starts at 125px (8000 LU), not at 100px.
        early:=func(body string) string {
            d:=g.Expand(`<style>body{margin:0}</style>`+body);d.Resolve(g);d.BoxTree(g)
            pr:=g.Project(d,med);t:=port.NewCells();pr.DisplayList(g,d,0,t)
            for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) { if displaylist.DlOp(t,a)==displaylist.DlImage() { return fmt.Sprint("I",displaylist.DlImageW(t,a),",",displaylist.DlImageH(t,a)) } }
            return "none"
        }
        check("page viewport: lengths filled before the projection are filled again",early(`<img src=a.png style="width:50vw;height:10vh">`),"I12800,2560")
        {
            // Paint resolves a radius when it builds its inputs, so 10vw is
            // the emitting projection's 40px, not the later one's 20px.
            d:=g.Expand(`<style>body{margin:0}</style><div style="width:100px;height:100px;background:red;border-radius:10vw"></div>`);d.Resolve(g)
            tape:=func(p *nomeapi.Projection) string { t:=port.NewCells();p.DisplayList(g,d,0,t);return fmt.Sprint(t.V) }
            pa:=g.Project(d,med);first:=tape(pa)
            pb:=g.Project(d,nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()});other:=tape(pb)
            check("page viewport: an earlier projection emitted after another paints at its own",fmt.Sprint(tape(pa)==first,first==other),"true false")
        }
        shaped:=strings.Fields(at(`<style>@page cover{margin:0 0 0 100px}</style><div style="page:cover"><div style="float:left;width:200px;height:40px;shape-outside:inset(0 25vw 0 0)"></div>ab</div><div>x<span style="float:footnote">n</span></div>`))
        check("page viewport: float shapes are the settled viewport's",shaped[1],"68@8000,913")
        // D1227: media queries in paged media ask the page box -- the DEFAULT
        // page's, the medium's (mediaqueries-4 2.4 / 4; css-page-3's page-size
        // cascading), so `@page` never depends on a query about itself. Chrome
        // answers the printer's paper whatever `@page` says
        // (docs/research/paged-viewport.md). They asked the config's 800x600.
        // `.a` is 10px tall, 100px where its query holds, so the next line's
        // `a` (68) is at y 1553 or 7313 (100px = 6400, plus the baseline 913).
        mq:=func(m nomeapi.Medium, query string) string {
            f:=strings.Fields(on(m,`<style>.a{height:10px} @media `+query+`{.a{height:100px}}</style><div class=a></div><div>ab</div>`))
            return f[1]
        }
        wide:=nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
        check("page media: width and height are the medium's box, not the config's",mq(med,"(max-width:500px) and (max-height:450px)")+" "+mq(med,"(min-width:700px)"),"68@0,7313 68@0,1553")
        check("page media: orientation and aspect-ratio follow the box",mq(med,"(orientation:portrait)")+" "+mq(wide,"(orientation:landscape) and (min-aspect-ratio:2/1)")+" "+mq(wide,"(orientation:portrait)"),"68@0,7313 68@0,7313 68@0,1553")
        vimg:=strings.Split(on(nomeapi.Medium{Inline:25600,FirstRoom:12800,NextRoom:12800,Mode:wm.WmVerticalRl(),Dir:wm.WmLtr()},`<style>.a{width:10px} @media (max-width:250px) and (min-height:350px){.a{width:100px}}</style><img class=a src=a.png style="height:10px">`),",")
        check("page media: a vertical medium's inline extent is its height",strings.Join(vimg[len(vimg)-2:],","),"6400,640]")
        check("page media: the device's own facts",mq(med,"print and (color) and (scripting:none) and (hover:none) and (prefers-color-scheme:light) and (resolution:1dppx) and (overflow-block:paged)"),"68@0,7313")
        // `@page`'s size and margins do not move the answer: the query asks
        // the default page, 400px, not the 300px page or its 200px area.
        check("page media: @page does not feed back into a query",strings.Fields(on(med,`<style>@page{size:300px;margin:0 50px} .a{height:10px} @media (max-width:350px){.a{height:100px}}</style><div class=a></div><div>ab</div>`))[1],"68@0,1553")
        check("page media: @page inside a query of the default page",strings.Fields(on(med,`<style>@media (min-width:350px){@page{margin:0 0 0 100px}}</style><img src=a.png style="width:50vw;height:10px">`))[1],"I0,273,9600,640]")
        {
            // Paint reads the cascade when it builds its inputs: a medium as
            // wide but taller answers `max-height` the other way, so painting
            // the first projection after it needs the first's cascade back.
            d:=g.Expand(`<style>body{margin:0} .a{height:20px;background:red} @media (max-height:500px){.a{background:green}}</style><div class=a></div>`);d.Resolve(g)
            tape:=func(p *nomeapi.Projection) string { t:=port.NewCells();p.DisplayList(g,d,0,t);return fmt.Sprint(t.V) }
            pa:=g.Project(d,med);first:=tape(pa)
            pb:=g.Project(d,nomeapi.Medium{Inline:25600,FirstRoom:51200,NextRoom:51200,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()});other:=tape(pb)
            check("page media: each projection paints its own medium's cascade",fmt.Sprint(tape(pa)==first,first==other),"true false")
        }
    }

    // C4 crashers (native and review) must complete or return a named resource refusal.
    // The raw fixtures are generated by Go native fuzzing, never by this gate.
    {
        type fuzzCase struct {Kind int32 `json:"kind"`; File string `json:"file"`; Origin string `json:"origin"`}
        var manifest struct {Cases []fuzzCase `json:"cases"`}
        raw,err:=os.ReadFile(filepath.Join(os.Args[1],"../fuzz/corpus.json"));if err!=nil {panic(err)}
        if err=json.Unmarshal(raw,&manifest);err!=nil {panic(err)}
        for _,c:=range manifest.Cases {if c.Origin=="seed" {continue}
            input,err:=os.ReadFile(filepath.Join(os.Args[1],"../fuzz",c.File));if err!=nil {panic(err)}
            result:=func()(answer string) {defer func(){if p:=recover();p!=nil {answer="panic: "+fmt.Sprint(p)}}();fuzzharness.Run(c.Kind,input);return "safe"}()
            check("fuzz-input "+c.File,result,"safe")
        }
        // D1202: forgiving-base64 was quadratic (a kth-live rescan per
        // sextet): 40 KB took 1.6 s, so 512 KiB took minutes. One pass
        // takes milliseconds; five seconds is two orders of margin.
        {
            in,out:=port.NewCells(),port.NewCells();for i:=0;i<524288;i++ {port.CellsPush(in,65+int32(i%26));if i%76==75 {port.CellsPush(in,10)}}
            start:=time.Now();ok:=base64.Decode(out,in,0,int32(len(in.V)));took:=time.Since(start)
            check("fuzz-input base64 512KiB decodes in one pass",fmt.Sprint(ok,len(out.V),took<5*time.Second),"1 393216 true")
        }
        if filter=="fuzz-input" {fmt.Printf("  engine fuzz-input: %d pass, %d fail\n",pass,fail);if fail!=0 {os.Exit(1)};return}
    }

    // SPEC 12.2: both locks govern real sheet preparation and emitted bytes.
    {
        source := `<style>@-nome-pdf {page-layout:two-page-right;hide-toolbar:true;num-copies:3}
            #ext{-nome-inset-inside:17px;-nome-pdf-role:BlockQuote}
            @media print {@-nome-pdf {page-mode:use-outlines}}
            @media screen {@-nome-pdf {page-layout:single-page}}</style><p id=ext>extensions</p>`
        cfg:=nomeapi.NewConfig();cfg.Setting("extensions","off");e:=nomeapi.New(cfg);d:=e.Expand(source)
        check("extensions off: property is unknown",d.Value(byID(d,"ext"),"-nome-inset-inside"),"")
        off:=e.Render(source,nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800})
        check("extensions off: no viewer descriptor",fmt.Sprint(bytes.Contains(off,[]byte("/HideToolbar"))),"false")
        cfg.Setting("extensions","on");e=nomeapi.New(cfg);d=e.Expand(source)
        check("extensions on: authored property resolves",d.Value(byID(d,"ext"),"-nome-inset-inside"),"17px")
        check("extensions on: inline property resolves",func() string { idoc:=e.Expand(`<p id=ext style='-NOME-inset-inside:19px'>x</p>`);return idoc.Value(byID(idoc,"ext"),"-nome-inset-inside") }(),"19px")
        on:=e.Render(source,nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800})
        check("extensions on: catalog descriptor",fmt.Sprint(bytes.Contains(on,[]byte("/PageLayout /TwoPageRight"))),"true")
        check("extensions on: viewer descriptor",fmt.Sprint(bytes.Contains(on,[]byte("/HideToolbar true"))),"true")
        check("extensions on: integer descriptor",fmt.Sprint(bytes.Contains(on,[]byte("/NumCopies 3"))),"true")
        check("extensions on: conditional descriptor",fmt.Sprint(bytes.Contains(on,[]byte("/PageMode /UseOutlines"))),"true")
        invalid:=e.Render(`<style>@-NOME-pdf{page-layout:two-page-right;page-layout:single-page extra;hide-toolbar:false;hide-toolbar:true!important;num-copies:3;num-copies:0;unknown:1}</style><p>x</p>`,nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800})
        check("extensions on: invalid later descriptor leaves valid layout",fmt.Sprint(bytes.Contains(invalid,[]byte("/PageLayout /TwoPageRight"))),"true")
        check("extensions on: important descriptor is ignored",fmt.Sprint(bytes.Contains(invalid,[]byte("/HideToolbar false"))),"true")
        check("extensions on: invalid later copy count leaves valid count",fmt.Sprint(bytes.Contains(invalid,[]byte("/NumCopies 3"))),"true")
        cfg.Resolver("mem",func(u string) resources.Outcome {return resources.Outcome{Kind:resources.Found,Bytes:[]byte(`@-nome-pdf{page-mode:use-thumbs}#ext{-nome-inset-inside:23px}`)}})
        linked:=`<link rel=stylesheet href="mem:extensions"><p id=ext>x</p>`
        e=nomeapi.New(cfg);d=e.Expand(linked);d.Resolve(e)
        check("extensions on: fetched property resolves",d.Value(byID(d,"ext"),"-nome-inset-inside"),"23px")
        check("extensions on: fetched PDF descriptors reach emission",fmt.Sprint(bytes.Contains(e.Render(linked,nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800}),[]byte("/PageMode /UseThumbs"))),"true")
        cfg.Setting("extensions","off");e=nomeapi.New(cfg);d=e.Expand(linked);d.Resolve(e)
        check("extensions off: fetched property is unknown",d.Value(byID(d,"ext"),"-nome-inset-inside"),"")
        check("extensions off: fetched descriptor is absent",fmt.Sprint(bytes.Contains(e.Render(linked,nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800}),[]byte("/PageMode"))),"false")
        cfg.Setting("extensions","on").Setting("pdf-ua","yes");e=nomeapi.New(cfg)
        uaSource:=`<!doctype html><html lang=en><title>Preferences</title><style>@-nome-pdf{hide-toolbar:true;display-doc-title:true}</style><p>x</p></html>`
        ua:=e.Render(uaSource,nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800})
        check("extensions PDF/UA: one viewer preferences dictionary",fmt.Sprint(bytes.Count(ua,[]byte("/ViewerPreferences"))),"1")
        why:=func()(msg string){defer func(){if r:=recover();r!=nil{msg=fmt.Sprint(r)}}();e.Render(strings.Replace(uaSource,"display-doc-title:true","display-doc-title:false",1),nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800});return}()
        check("extensions PDF/UA: hidden title refuses by name",why,"extensions-pdf-ua-title-hidden")
        cfg.Setting("extensions","off").Setting("pdf-ua","no");nomeapi.New(cfg)
    }


    // SPEC 2.2: imposition is an emission setting; five logical pages remain five.
    // 2-up: ceil(5/2)=3 sides, 2*100px by80px =150pt by60pt.
    // 4-up: ceil(5/4)=2 sides, 2*100px by2*80px =150pt by120pt.
    // Folio: pad5 to8, two sheets/two sides each =4 PDF pages.
    {
        var source strings.Builder
        source.WriteString(`<!doctype html><html lang=en><head><title>Sheets</title><style>@page{size:100px 80px;margin:0}body{margin:0;font:12px sans-serif}section{height:60px}section+section{break-before:page}h1{font:12px sans-serif;margin:0;bookmark-level:1}a{font:12px sans-serif}</style></head><body>`)
        for i:=0;i<5;i++ {fmt.Fprintf(&source,`<section><h1 id="ip%d">Page%d</h1><a href="#ip4">target</a> <a href="https://example.org/u%d">URI</a></section>`,i,i,i)}
        source.WriteString(`</body></html>`)
        cfg:=nomeapi.NewConfig().Setting("extensions","off").Setting("conformance","none").Setting("pdf-ua","no").Setting("imposition","cut").Setting("n-up","1").Setting("duplex","simplex")
        e:=nomeapi.New(cfg);d:=e.Expand(source.String());d.Resolve(e)
        medium:=nomeapi.Medium{Inline:6400,FirstRoom:5120,NextRoom:5120}
        logical:=e.Project(d,medium)
        check("imposition: source has five logical pages",fmt.Sprint(logical.Pages()),"5")
        base:=e.Emit(logical,d)
        pageCount:=func(pdf []byte)int{return len(regexp.MustCompile(`/Type\s*/Page(?:\s|/)`).FindAllIndex(pdf,-1))}
        for _,row:=range []struct{name,mode,up,duplex,box string;pages,forms int}{
            {"one-up","cut","1","simplex","/MediaBox [0 0 75 60]",5,0},
            {"two-up","cut","2","simplex","/MediaBox [0 0 150 60]",3,5},
            {"four-up","cut","4","simplex","/MediaBox [0 0 150 120]",2,5},
            {"fold","fold","2","flip-long-edge","/MediaBox [0 0 150 60]",4,5},
            {"fold-short","fold","2","flip-short-edge","/MediaBox [0 0 150 60]",4,5},
        } {
            cfg.Setting("imposition",row.mode).Setting("n-up",row.up).Setting("duplex",row.duplex);e=nomeapi.New(cfg)
            pdf:=e.Render(source.String(),medium)
            check("imposition "+row.name+": physical page count",fmt.Sprint(pageCount(pdf)),fmt.Sprint(row.pages))
            check("imposition "+row.name+": media boxes",fmt.Sprint(bytes.Count(pdf,[]byte(row.box))),fmt.Sprint(row.pages))
            check("imposition "+row.name+": each logical page is a Form",fmt.Sprint(bytes.Count(pdf,[]byte("/Subtype /Form"))),fmt.Sprint(row.forms))
            if row.up=="1" {check("imposition one-up: old PDF bytes",fmt.Sprint(bytes.Equal(base,pdf)),"true")}
            tmp,err:=os.CreateTemp("","nome-engine-impose-*.pdf");if err!=nil{panic(err)}
            if _,err=tmp.Write(pdf);err!=nil{panic(err)};tmp.Close()
            _,err=exec.Command("qpdf","--check",tmp.Name()).CombinedOutput();os.Remove(tmp.Name())
            check("imposition "+row.name+": qpdf --check",fmt.Sprint(err),"<nil>")
        }
        cfg.Setting("imposition","cut").Setting("n-up","1").Setting("duplex","flip-long-edge");e=nomeapi.New(cfg)
        long:=e.Render(source.String(),medium)
        check("imposition duplex long: viewer preference",fmt.Sprint(bytes.Contains(long,[]byte("/Duplex /DuplexFlipLongEdge"))),"true")
        check("imposition duplex long: moves the bytes",fmt.Sprint(!bytes.Equal(base,long)),"true")
        cfg.Setting("duplex","flip-short-edge");e=nomeapi.New(cfg);short:=e.Render(source.String(),medium)
        check("imposition duplex short: viewer preference",fmt.Sprint(bytes.Contains(short,[]byte("/Duplex /DuplexFlipShortEdge"))),"true")
        check("imposition duplex short: differs from long",fmt.Sprint(!bytes.Equal(long,short)),"true")
        refused:=func(f func())(why string){defer func(){if r:=recover();r!=nil{why=fmt.Sprint(r)}}();f();return "no refusal"}
        cfg.Setting("n-up","2").Setting("pdf-ua","yes");e=nomeapi.New(cfg)
        check("imposition tagged: named refusal",refused(func(){e.Render(source.String(),medium)}),"imposition-tagged-pdf")
        cfg.Setting("pdf-ua","no").Setting("n-up","4").Setting("imposition","fold");e=nomeapi.New(cfg)
        check("imposition fold four-up: named refusal",refused(func(){e.Render(source.String(),medium)}),"imposition-unsupported-fold")
        cfg.Setting("imposition","cut").Setting("n-up","1").Setting("duplex","simplex").Setting("pdf-ua","no");nomeapi.New(cfg)
    }

	// SPEC 5.3: a stock resolver is opt-in and feeds the ordinary sheet cache.
	{
	 root,err:=os.MkdirTemp("","nome-engine-policy-");if err!=nil {panic(err)};defer os.RemoveAll(root)
	 root,err=filepath.EvalSymlinks(root);if err!=nil {panic(err)}
	 if err=os.WriteFile(filepath.Join(root,"theme.css"),[]byte("#stock{color:purple}"),0600);err!=nil {panic(err)}
	 cfg:=nomeapi.NewConfig();cfg.BaseURL="file://"+root+"/doc.html"
	 cfg.Resolver("file",resources.Files(root,resources.FileOptions{Extensions:[]string{".css"}}))
	 engine:=nomeapi.New(cfg);doc:=engine.Expand(`<style>#stock{color:green}</style><link rel=stylesheet href=theme.css><p id=stock>ok</p>`)
	 check("stock resolver: before resolve keeps inline sheet",doc.Value(byID(doc,"stock"),"color"),"green")
	 doc.Resolve(engine)
	 check("stock resolver: confined file reaches cascade",doc.Value(byID(doc,"stock"),"color"),"purple")
	 check("stock resolver: repeat resolve keeps parsed bytes",fmt.Sprint(doc.Resolve(engine)),"0")
	 cfg2:=nomeapi.NewConfig();cfg2.BaseURL=cfg.BaseURL
	 engine2:=nomeapi.New(cfg2);doc2:=engine2.Expand(`<style>#stock{color:green}</style><link rel=stylesheet href=theme.css><p id=stock>ok</p>`);doc2.Resolve(engine2)
	 check("stock resolver: default config grants no file access",doc2.Value(byID(doc2,"stock"),"color"),"green")
	}

	// SPEC 5.5: exercise actual stage boundaries, not just limit-kind constants.
	{
		root, err := os.MkdirTemp("", "nome-engine-limits-")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(root)
		if output, err := exec.Command("python3", filepath.Join(os.Args[1], "../../kin/scripts/limits-fixtures"), root).CombinedOutput(); err != nil {
			panic(string(output))
		}
		reset := func() {
			for k := int32(0); k < 13; k++ {
				port.InstallLimit(k, 0, false)
			}
		}
		defer reset()
		caught := func(f func()) (why string) {
			defer func() {
				if r := recover(); r != nil {
					why = fmt.Sprint(r)
				}
			}()
			f()
			return
		}
        for i,source:=range []string{`<!DOCTYPE html PUBLIC "long-public-identifier" "long-system-identifier"><p>x</p>`,`<?target long-processing-instruction-data?><p>x</p>`}{
            reset();e:=nomeapi.New(nomeapi.NewConfig());why:=caught(func(){e.Expand(source)})
            check(fmt.Sprintf("production limit: noncontainer payload is not a child link %d",i),why,"")
        }
		for _, name := range []string{"pixels", "pixels-total", "fetches", "tree-depth", "import-depth", "stage-ms"} {
			reset()
			input, err := os.ReadFile(filepath.Join(root, "prod-"+name+".html"))
			if err != nil {
				panic(err)
			}
			c := nomeapi.NewConfig()
			c.Limit(name, 0)
			c.Setting("pdf-ua", "no")
			c.Resolver("file", resources.Files(root, resources.FileOptions{}))
			e := nomeapi.New(c)
			why := caught(func() { e.Render(string(input), nomeapi.Medium{Inline: 19200, FirstRoom: 12800, NextRoom: 16000}) })
			check("production limit: named "+name, fmt.Sprint(strings.Contains(why, "NOME_LIMIT_"+strings.ToUpper(strings.ReplaceAll(name, "-", "_")))), "true")
		}
		for _, name := range []string{"tree-100k", "template-100k"} {
			reset()
			input, err := os.ReadFile(filepath.Join(root, "prod-"+name+".html"))
			if err != nil {
				panic(err)
			}
			e := nomeapi.New(nomeapi.NewConfig())
			why := caught(func() { e.Expand(string(input)) })
			check("production limit: default refuses "+name, fmt.Sprint(strings.Contains(why, "NOME_LIMIT_TREE_DEPTH")), "true")
		}
		reset()
		calls := 0
		c := nomeapi.NewConfig()
		c.Limit("fetches", 1)
		c.Resolver("memo", func(string) resources.Outcome {
			calls++
			return resources.Outcome{Kind: resources.Failed, Message: "resolver-timeout"}
		})
		c.Expander("x-cache", func(ctx *nomeapi.Context) nomeapi.Answer { ctx.Resource("memo:once"); return nomeapi.Answer{} })
		e := nomeapi.New(c)
		d := e.Expand(`<x-cache></x-cache><img src="memo:once">`)
		why := caught(func() { d.Resolve(e); d.Resolve(e) })
		check("production limit: cached failure survives context and resolve rounds", why, "")
		check("production limit: cached failure charges one fetch", fmt.Sprint(calls), "1")
		reset()
	}

	// GCPM 3 2.6/2.7: distinct generated pseudos, with originating-element
	// selectors and inheritance. Parsing/cascade is preparation, not placement.
	{
		fe := nomeapi.New(nil)
		fd := fe.Expand(`<style>.note{float:footnote;color:green}.note::footnote-call{content:counter(footnote);vertical-align:super;color:red}.note::footnote-marker{content:counter(footnote) ". ";color:blue}#n::footnote-call{color:purple}</style><p><span class=note id=n>Note</span></p>`)
		fn := byID(fd, "n")
		check("footnote cascade: call content", fd.PseudoWinner(fe, fn, "footnote-call", "content"), "counter(footnote)")
		check("footnote cascade: marker content", fd.PseudoWinner(fe, fn, "footnote-marker", "content"), `counter(footnote) ". "`)
		check("footnote cascade: specificity", fd.PseudoValue(fe, fn, "footnote-call", "color"), "purple")
		check("footnote cascade: marker distinct from call", fd.PseudoValue(fe, fn, "footnote-marker", "color"), "blue")
		check("footnote cascade: originating style unchanged", fd.Value(fn, "color"), "green")
		check("footnote cascade: call vertical align", fd.PseudoValue(fe, fn, "footnote-call", "vertical-align"), "super")
	}


	// D1167: CSS Variables 1 §3.2, pending substitution is a whole shorthand.
	{
		ve := nomeapi.New(nil)
		vd := ve.Expand(`<style>body{color:green}#v{--c:teal;--bg:#336699;--a:1px 2px;--b:3px 4px;border:1px solid var(--c);background:var(--bg);margin:var(--a) var(--b);padding:var(--missing,var(--also,5px 6px));border-left-width:7px}#bad{margin:9px;margin:var(--absent);border:2px solid var(--wrong,12px);color:var(--none)}#n{--x:var(--y);--y:8px 10px;margin:var(--x)}#i{--a:inherit;margin:var(--a)}#v::before{--p:11px 12px;margin:var(--p);border:3px solid var(--c)}</style><body><div id=v></div><div id=bad></div><div id=n></div><div id=i></div></body>`)
		for _, tc := range []struct{id,prop,want string}{
			{"v","border-top-width","1px"},{"v","border-top-style","solid"},{"v","border-top-color","teal"},{"v","border-left-width","7px"},
			{"v","background-color","#336699"},{"v","background-image","none"},
			{"v","margin-top","1px"},{"v","margin-right","2px"},{"v","margin-bottom","3px"},{"v","margin-left","4px"},
			{"v","padding-top","5px"},{"v","padding-right","6px"},
			{"bad","margin-top","0"},{"bad","border-top-style","none"},{"bad","color","green"},
			{"n","margin-top","8px"},{"n","margin-left","10px"},{"i","margin-top","0"},
		}{check("pending shorthand: "+tc.id+" "+tc.prop,vd.Value(byID(vd,tc.id),tc.prop),tc.want)}
		check("pending shorthand: pseudo margin",vd.PseudoValue(ve,byID(vd,"v"),"before","margin-right"),"12px")
		check("pending shorthand: pseudo border",vd.PseudoValue(ve,byID(vd,"v"),"before","border-top-color"),"teal")
		wd := ve.Expand(`<style>body{margin:13px 17px;color:green;border-image-source:url(x.svg)}#w{margin:var(--absent,inherit);border:var(--absent,inherit)}#w::before{margin:var(--absent,inherit)}#adj{--a:1px;--b:2px;margin:var(--a)var(--b)}#unit{--n:12;margin:7px;margin:var(--n)px}#over{--v:5px 6px;margin-top:99px;margin:var(--v)!important;margin-left:12px}</style><body><div id=w></div><div id=adj></div><div id=unit></div><div id=over></div></body>`)
		for _, tc := range []struct{id,prop,want string}{
			{"w","margin-top","13px"},{"w","margin-left","17px"},{"w","border-image-source","url(x.svg)"},
			{"adj","margin-top","1px"},{"adj","margin-right","2px"},{"unit","margin-top","0"},
			{"over","margin-top","5px"},{"over","margin-left","6px"},
		}{check("pending shorthand: boundary "+tc.id+" "+tc.prop,wd.Value(byID(wd,tc.id),tc.prop),tc.want)}
		check("pending shorthand: substituted inherit pseudo",wd.PseudoValue(ve,byID(wd,"w"),"before","margin-right"),"17px")
		ed := ve.Expand(`<style>body{color:purple}#pct{--n:12;margin:var(--n)%}#fn{--f:rgb;background:var(--f)(10 20 30)}#empty{--e:;margin:var(--e,8px) 4px;padding:var(--missing,)5px}#blank{--e:;margin:var(--e,8px);color:var(--e,green)}#comment{--s:/;background-image:var(--s)*comment*/url(x.svg)}</style><body><div id=pct></div><div id=fn></div><div id=empty></div><div id=blank></div><div id=comment></div></body>`)
		for _,tc:=range []struct{id,prop,want string}{
			{"pct","margin-top","0"},{"fn","background-color","transparent"},{"empty","margin-top","4px"},{"empty","margin-right","4px"},{"empty","padding-top","5px"},{"blank","margin-top","0"},{"blank","color","purple"},{"comment","background-image","none"},
		}{check("pending shorthand: token law "+tc.id+" "+tc.prop,ed.Value(byID(ed,tc.id),tc.prop),tc.want)}
	}

	// --- the shape SPEC 8 names
	eng := nomeapi.New(nil)
	d := eng.Expand(`<html><head><style>p{color:red}</style></head>` +
		`<body><p id=t>hi</p></body></html>`)
	el := byID(d, "t")
	check("a document cascades an inline style sheet",
		d.Value(el, "color"), "red")
	// `visibility` RATHER THAN `display`, and the swap is the point: this
	// row asked for `display` and wanted `inline` until `NewConfig` began
	// carrying HTML's user-agent sheet, which declares `block` on every `p`
	// there is. The fixture had recorded the ABSENCE of that sheet as a
	// fact about initial values. `visibility` is a property the sheet does
	// not mention on a `p`, so the row asks what it meant to ask.
	check("and answers the initial value for what nothing declared",
		d.Value(el, "visibility"), "visible")
	// AND A LEGACY `page-break-*` IS ITS `break-*` (D937), css-break-3 §3.4's
	// map: `always` is `page`, and the rest are themselves.
	d = eng.Expand(`<html><head><style>p{page-break-before:always;page-break-inside:avoid}</style></head>` +
		`<body><p id=t>hi</p></body></html>`)
	check("a legacy page-break-before: always computes break-before: page",
		d.Value(byID(d, "t"), "break-before")+" "+d.Value(byID(d, "t"), "break-inside"),
		"page avoid")
	// AND `overflow` IS A SHORTHAND OF `overflow-x` AND `overflow-y` (D945),
	// css-overflow-3 §3.1, which the vendored mdn row does not say: one value
	// sets both and two set them in that order.
	d = eng.Expand(`<html><head><style>#t{overflow:hidden}#u{overflow:clip auto}</style></head>` +
		`<body><p id=t>hi</p><p id=u>hi</p></body></html>`)
	check("overflow sets overflow-x and overflow-y",
		d.Value(byID(d, "t"), "overflow-x")+" "+d.Value(byID(d, "t"), "overflow-y")+" "+
			d.Value(byID(d, "u"), "overflow-x")+" "+d.Value(byID(d, "u"), "overflow-y"),
		"hidden hidden clip auto")

	// --- inheritance across the tree
	d = eng.Expand(`<html><head><style>body{color:blue}</style></head>` +
		`<body><div><p id=t>hi</p></div></body></html>`)
	check("an inherited property reaches down the tree",
		d.Value(byID(d, "t"), "color"), "blue")

	// --- an expander, which is the whole reason the API exists
	cfg := nomeapi.NewConfig()
	cfg.Expander("x-card", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{
			Shadow:   "<b>" + c.Attr("label") + "</b>",
			Children: "",
			State:    `{"v":1}`,
		}
	})
	eng2 := nomeapi.New(cfg)
	d = eng2.Expand(`<html><body><x-card id=t label=Hello></x-card></body></html>`)
	check("an expander is reached and sees its attributes",
		shadowText(d, byID(d, "t")), "Hello")

	// --- one that declines, which is still an expansion
	cfg2 := nomeapi.NewConfig()
	seen := 0
	cfg2.Expander("x-icon", func(c *nomeapi.Context) nomeapi.Answer {
		seen++
		return nomeapi.Answer{Declined: true}
	})
	d = nomeapi.New(cfg2).Expand(
		`<html><body><x-icon></x-icon></body></html>`)
	check("a declining expander runs exactly once",
		fmt.Sprint(seen), "1")

	// --- a user sheet, which no document names
	d = eng.Expand(`<html><head><style>p{color:red}</style></head>` +
		`<body><p id=t>hi</p></body></html>`)
	d.AddSheet(eng, "p{color:green !important}", 1 /* user */)
	// The sheet arrived after the cascade ran, so it changes nothing until
	// the document is cascaded again -- which is the honest behaviour for a
	// value, and the check is here to say so rather than to hide it.
	check("a sheet added after the cascade does not retroactively apply",
		d.Value(byID(d, "t"), "color"), "red")

	// --- the bundle round trip, through the public API
	d = eng.Expand(`<html><head><style>p{color:red}</style></head>` +
		`<body><p id=t>hi</p></body></html>`)
	text := d.Marshal()
	back, err := nomeapi.Unmarshal(text)
	if err != nil {
		check("a document round trips", err.Error(), "no error")
	} else {
		check("a document round trips", back.Marshal(), text)
		check("and the round trip keeps the cascade's answers",
			back.Value(byID(back, "t"), "color"), "red")
	}
	_, err = nomeapi.Unmarshal("1 2 3")
	check("a bundle this build cannot read is refused",
		fmt.Sprint(err != nil), "true")

	// --- the resolve phase: a `<link rel=stylesheet>` is fetched, not
	// --- fetched by `Expand`, and lands where the document put it.
	cfgR := nomeapi.NewConfig()
	cfgR.BaseURL = "https://example.org/a/"
	calls := 0
	cfgR.Resolver("https", func(u string) resources.Outcome {
		calls++
		switch u {
		case "https://example.org/a/one.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("p{color:red;width:1px}")}
		case "https://example.org/a/two.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("p{color:blue}")}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engR := nomeapi.New(cfgR)
	d = engR.Expand(`<html><head><link rel=stylesheet href=one.css>` +
		`<style>p{color:green}</style></head><body><p id=t>hi</p></body></html>`)
	check("Expand does not fetch, so a linked sheet is not there yet",
		d.Value(byID(d, "t"), "width"), "auto")
	check("and the inline sheet still applies",
		d.Value(byID(d, "t"), "color"), "green")
	check("the resolve phase loads it", fmt.Sprint(d.Resolve(engR)), "1")
	check("and what it declared is in the cascade",
		d.Value(byID(d, "t"), "width"), "1px")
	// THE ORDER IS THE DOCUMENT'S, not the order things were fetched in:
	// the `<link>` comes first, so the later `<style>` wins on order of
	// appearance. A resolve phase that appended would answer `red`.
	check("and the `<style>` after it still wins on order",
		d.Value(byID(d, "t"), "color"), "green")

	d = engR.Expand(`<html><head><style>p{color:green}</style>` +
		`<link rel=stylesheet href=one.css></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engR)
	check("and a `<link>` after a `<style>` wins for the same reason",
		d.Value(byID(d, "t"), "color"), "red")

	// SPEC 5.3 RULE 7: the PARSED form is cached, not only the bytes.
	calls = 0
	d = engR.Expand(`<html><head><link rel=stylesheet href=one.css>` +
		`<link rel=stylesheet href=one.css></head><body><p id=t>hi</p></body></html>`)
	check("two links to one URL are two sheets", fmt.Sprint(d.Resolve(engR)), "2")
	check("and the resolver was called once", fmt.Sprint(calls), "1")

	d = engR.Expand(`<html><head><link rel=stylesheet href=gone.css>` +
		`</head><body><p id=t>hi</p></body></html>`)
	check("a link that does not resolve loads nothing",
		fmt.Sprint(d.Resolve(engR)), "0")
	check("and the document renders without it",
		d.Value(byID(d, "t"), "color"), "canvastext")

	d = engR.Expand(`<html><head><base href="https://example.org/b/">` +
		`<link rel=stylesheet href=../a/two.css></head>` +
		`<body><p id=t>hi</p></body></html>`)
	d.Resolve(engR)
	check("a `<base href>` is what a link resolves against",
		d.Value(byID(d, "t"), "color"), "blue")

	d = engR.Expand(`<html><head><link rel=alternate href=one.css>` +
		`</head><body><p id=t>hi</p></body></html>`)
	check("a link that is not a stylesheet is not one",
		fmt.Sprint(d.Resolve(engR)), "0")

	// --- `@import`, which is the other way a sheet names a sheet
	cfgI := nomeapi.NewConfig()
	cfgI.BaseURL = "https://example.org/a/"
	icalls := 0
	cfgI.Resolver("https", func(u string) resources.Outcome {
		icalls++
		switch u {
		case "https://example.org/a/top.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte(`@import "mid.css"; p{color:red}`)}
		case "https://example.org/a/mid.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte(`@import url(deep.css); p{color:blue;width:2px}`)}
		case "https://example.org/a/deep.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte(`p{color:green;height:3px}`)}
		case "https://example.org/a/loop.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte(`@import url("loop.css"); p{width:5px}`)}
		// A CSS ESCAPE IN A URL IS PART OF THE TOKEN AND NOT OF THE
		// REFERENCE: `url(esc\2e css)` refers to `esc.css`, which is
		// this file. Before D556 the bytes went to the URL parser as
		// written and it percent-encoded the backslash.
		case "https://example.org/a/esc.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte(`p{height:7px}`)}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engI := nomeapi.New(cfgI)
	d = engI.Expand(`<html><head><link rel=stylesheet href=top.css>` +
		`</head><body><p id=t>hi</p></body></html>`)
	check("an @import is followed", fmt.Sprint(d.Resolve(engI)), "3")
	// D556: the escape is decoded before the reference is resolved.
	dEsc := engI.Expand(`<html><head><style>@import url(esc\2e css);</style>` +
		`</head><body><p id=t>hi</p></body></html>`)
	check("a CSS escape in an @import url is decoded",
		fmt.Sprint(dEsc.Resolve(engI)), "1")
	// THE IMPORTED RULES COME FIRST, which CSS says of an `@import`: its
	// rules act as though written where it is, and it may only precede the
	// sheet's own -- so the importing sheet wins the tie.
	check("and the importing sheet's own rules win the tie",
		d.Value(byID(d, "t"), "color"), "red")
	check("what an import declares and the importer does not is there",
		d.Value(byID(d, "t"), "width"), "2px")
	check("and so is what an import's import declares",
		d.Value(byID(d, "t"), "height"), "3px")

	// --- `@import ... layer(name)`, which declares a layer from the
	// --- IMPORTING sheet.
	cfgL := nomeapi.NewConfig()
	cfgL.BaseURL = "https://example.org/a/"
	cfgL.Resolver("https", func(u string) resources.Outcome {
		switch u {
		case "https://example.org/a/base.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("p{color:red}")}
		case "https://example.org/a/nest.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("@layer inner { p{color:teal} } p{width:9px}")}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engL := nomeapi.New(cfgL)
	// A LAYER LOSES TO THE UNLAYERED, which is what puts the imported
	// sheet's `red` behind the importing sheet's `blue` even though the
	// import comes first.
	d = engL.Expand(`<html><head><style>` +
		`@import url(base.css) layer(theme); p{color:blue}` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engL)
	check("an import into a layer loses to the unlayered sheet that named it",
		d.Value(byID(d, "t"), "color"), "blue")

	d = engL.Expand(`<html><head><style>` +
		`@layer theme { p{color:lime} } @import url(base.css) layer(theme);` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engL)
	// ONE LAYER, TWO PLACES: the `@layer theme` block and the import name
	// the same layer, so the later of the two wins -- and the import's
	// rules come BEFORE the sheet that named it, so `lime` is later.
	check("and the import names the same layer a @layer block does",
		d.Value(byID(d, "t"), "color"), "lime")

	d = engL.Expand(`<html><head><style>` +
		`@import url(nest.css) layer(outer); @layer outer.inner { p{color:navy} }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engL)
	check("a layer inside an imported sheet is a sub-layer of it",
		d.Value(byID(d, "t"), "color"), "navy")
	check("and the rest of the imported sheet is still there",
		d.Value(byID(d, "t"), "width"), "9px")

	d = engL.Expand(`<html><head><style>` +
		`@import url(base.css) layer();` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	check("layer() with no name is a malformed import and is dropped",
		fmt.Sprint(d.Resolve(engL)), "0")

	// --- `supports()` and a media query list on an `@import`
	cfgC := nomeapi.NewConfig()
	cfgC.BaseURL = "https://example.org/a/"
	ccalls := 0
	cfgC.Resolver("https", func(u string) resources.Outcome {
		ccalls++
		if u == "https://example.org/a/cond.css" {
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("p{color:olive}")}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engC := nomeapi.New(cfgC)
	d = engC.Expand(`<html><head><style>` +
		`@import url(cond.css) supports(display: flex);` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engC)
	check("a supports() an engine satisfies performs the import",
		d.Value(byID(d, "t"), "color"), "olive")

	ccalls = 0
	d = engC.Expand(`<html><head><style>` +
		`@import url(cond.css) supports(display: zonk);` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	check("one it does not is never performed",
		fmt.Sprint(d.Resolve(engC)), "0")
	// AND NOTHING WAS FETCHED, which is the difference between a
	// `supports()` and a media list: a static condition means there is
	// nothing to fetch, not a sheet that applies nothing.
	check("and nothing was fetched for it", fmt.Sprint(ccalls), "0")

	// PRINT IS THE MEDIUM, because nome is a print engine and its config
	// says so -- which is what makes this pair the right way round and is
	// worth stating, because the obvious guess is the other one.
	d = engC.Expand(`<html><head><style>` +
		`@import url(cond.css) print;` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engC)
	check("a media list that matches lets the import apply",
		d.Value(byID(d, "t"), "color"), "olive")

	ccalls = 0
	d = engC.Expand(`<html><head><style>` +
		`@import url(cond.css) screen;` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	check("one that does not is still LOADED", fmt.Sprint(d.Resolve(engC)), "1")
	check("and applies nothing", d.Value(byID(d, "t"), "color"), "canvastext")
	// A MARK AND NOT A PRUNE (D216): the sheet was fetched and parsed, and
	// what did not happen is its rules applying. The medium is not a
	// property of a sheet.
	check("but it was fetched, because the medium is not a property of a sheet",
		fmt.Sprint(ccalls), "1")

	icalls = 0
	d = engI.Expand(`<html><head><link rel=stylesheet href=loop.css>` +
		`</head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engI)
	check("a cycle of imports terminates",
		d.Value(byID(d, "t"), "width"), "5px")
	check("and the resolver saw the URL once", fmt.Sprint(icalls), "1")

	// --- images: the resolve phase reads a header, not the pixels
	cfgM := nomeapi.NewConfig()
	cfgM.BaseURL = "https://example.org/i/"
	mcalls := 0
	cfgM.Resolver("https", func(u string) resources.Outcome {
		mcalls++
		switch u {
		case "https://example.org/i/a.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(7, 11)}
		case "https://example.org/i/b.jpg":
			return resources.Outcome{Kind: resources.Found, Bytes: oneJPEG(64, 32)}
		case "https://example.org/i/notanimage":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("hello")}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engM := nomeapi.New(cfgM)
	d = engM.Expand(`<html><body><img id=t src=a.png><img id=u src=b.jpg>` +
		`</body></html>`)
	check("the resolve phase reads an image's header",
		fmt.Sprint(d.Resolve(engM)), "2")
	w, h, ok := d.ImageOf(byID(d, "t"))
	check("a PNG's intrinsic size", fmt.Sprintf("%d %d %v", w, h, ok),
		"7 11 true")
	// HEIGHT BEFORE WIDTH is the one field order in JPEG nobody guesses
	// right, and this row is what would catch getting it the other way.
	w, h, ok = d.ImageOf(byID(d, "u"))
	check("and a JPEG's", fmt.Sprintf("%d %d %v", w, h, ok), "64 32 true")

	mcalls = 0
	d = engM.Expand(`<html><body><img id=t src=a.png><img id=u src=a.png>` +
		`</body></html>`)
	d.Resolve(engM)
	check("two images at one URL are read once", fmt.Sprint(mcalls), "1")
	w, h, _ = d.ImageOf(byID(d, "u"))
	check("and both know their size", fmt.Sprintf("%d %d", w, h), "7 11")

	d = engM.Expand(`<html><body><img id=t src=notanimage></body></html>`)
	d.Resolve(engM)
	_, _, ok = d.ImageOf(byID(d, "t"))
	check("bytes that are not an image are not a size",
		fmt.Sprint(ok), "false")

	d = engM.Expand(`<html><body><img id=t src=gone.png></body></html>`)
	check("and an image that does not resolve is not fetched twice",
		fmt.Sprint(d.Resolve(engM)), "0")

	// WHAT AN ELEMENT REPRESENTS -- HTML 15.4, and the part of it a NAME cannot
	// answer. 15.4 says eight elements `can be replaced elements` and for four of
	// them whether one IS depends on what it represents, which is a question about
	// a RESOURCE. kin has held that rule and its own gate since D745; what nothing
	// asked until now is the HOST answering the question, and `Display` was
	// consequently the one arena in the embedder API no gate read at all.
	shape := func(doc *nomeapi.Document, e *nomeapi.Engine, id string) string {
		el := byID(doc, id)
		a := doc.Display(e)
		un := port.CellsAt(a, el*display.DpSize()+display.DpReplaced())
		k := "ordinary"
		if un == tags.UnReplaced() {
			k = "replaced"
		}
		if port.CellsAt(a, el*display.DpSize()+display.DpOuter()) == display.OtNone() {
			k += " none"
		}
		return k
	}

	// 15.4.1: `The audio element, WHEN IT IS EXPOSING A USER INTERFACE, is
	// expected to be treated as a replaced element ... When an audio element is
	// not exposing a user interface, the user agent is expected to force its
	// display property to compute to none, IRRESPECTIVE OF CSS RULES`.
	//
	// AND `irrespective of CSS rules` IS WHY THIS CANNOT BE A SHEET: the second
	// row writes `display: block` in an author sheet, which beats every UA rule
	// there is, and the answer is still none.
	d = engM.Expand(`<html><body><audio id=t></audio><audio id=u controls></audio>` +
		`</body></html>`)
	d.Resolve(engM)
	check("an audio with no controls is forced to display none",
		shape(d, engM, "t"), "ordinary none")
	check("and an audio with controls is a replaced element",
		shape(d, engM, "u"), "replaced")

	cfgN := nomeapi.NewConfig()
	cfgN.BaseURL = "https://example.org/i/"
	cfgN.Sheet("audio { display: block }", 1)
	cfgN.Resolver("https", func(u string) resources.Outcome {
		return resources.Outcome{Kind: resources.Absent}
	})
	engN := nomeapi.New(cfgN)
	d = engN.Expand(`<html><body><audio id=t></audio></body></html>`)
	d.Resolve(engN)
	check("and an author sheet cannot say otherwise",
		shape(d, engN, "t"), "ordinary none")

	// AND PRESENCE IS THE TEST AND NOT THE VALUE, which is the whole reason
	// `HasAttr` exists beside `Attr`: `controls` is one of HTML's BOOLEAN
	// attributes, so `<audio controls>` carries a `controls` whose value is the
	// empty string. A host testing the value would force none on both rows.
	d = engM.Expand(`<html><body><audio id=t controls=""></audio></body></html>`)
	d.Resolve(engM)
	check("a boolean attribute is present though its value is empty",
		shape(d, engM, "t"), "replaced")

	// THE BOX TREE, which a `Document` answers because it needs no medium --
	// SPEC 2.2.1: `it is built from the Document and the computed display
	// values, neither of which a page number can move`.
	//
	// AND THESE ROWS EXIST BECAUSE `bt-build` HAD NO CALLER OUTSIDE A GATE
	// (D824): it has been right since D235 and nothing in a host had ever asked
	// it for a tree, which is why the projection loop had nowhere to start.
	cfgBT := nomeapi.NewConfig()
	engBT := nomeapi.New(cfgBT)
	dBT := engBT.Expand(`<html><body><div id=a><p>x</p><p>y</p></div></body></html>`)
	check("a document has a box tree with a root",
		fmt.Sprint(dBT.BoxTree(engBT) >= 0), "true")
	// THE ROOT IS A BLOCK, which CSS Display 3 2.8 forces whatever the root
	// element's own `display` says.
	check("and the root box is a block",
		fmt.Sprint(dBT.BoxAt(engBT, dBT.BoxTree(engBT), boxtree.BfOuter()) ==
			display.OtBlock()), "true")
	// AND A BOX'S CHILDREN ARE A CONTIGUOUS RUN, which is what `BfFirst` and
	// `BfCount` address -- the arena is flat and the tree is the run.
	bodyBox := dBT.BoxKid(engBT, dBT.BoxTree(engBT), 0)
	divBox := dBT.BoxKid(engBT, bodyBox, 0)
	check("and the div box has the two paragraphs as its children",
		fmt.Sprint(dBT.BoxAt(engBT, divBox, boxtree.BfCount())), "2")
	// AND `display: none` MAKES NO BOX AT ALL, which is the one answer a box
	// tree gives that the element tree cannot.
	dBT2 := engBT.Expand(`<html><head><style>p{display:none}</style></head>` +
		`<body><div id=a><p>x</p><p>y</p></div></body></html>`)
	bodyBox2 := dBT2.BoxKid(engBT, dBT2.BoxTree(engBT), 0)
	divBox2 := dBT2.BoxKid(engBT, bodyBox2, 0)
	check("and a display:none child makes no box",
		fmt.Sprint(dBT2.BoxAt(engBT, divBox2, boxtree.BfCount())), "0")
	// AND THE TREE IS KEPT, not rebuilt -- the same root twice, which is the
	// cache `disp` and `pgen` beside it also keep.
	check("and the tree is built once and kept",
		fmt.Sprint(dBT.BoxTree(engBT) == dBT.BoxTree(engBT)), "true")

	// AND THE RESOLVE PHASE DROPS IT, which is the row a surviving mutation
	// asked for. The tree is built FROM the display arena, and `Resolve` already
	// dropped that -- so a box tree cached across the phase would outlive the
	// facts underneath it. THE SHAPE ITSELF CHANGES: an `<object>` whose data
	// did not arrive becomes an ordinary element, and an ordinary element's
	// children are VISITED where a replaced element's are not. So this row is
	// also where `<object>`'s fallback content reaches the box tree at last.
	dFB := engM.Expand(`<html><body><object id=t data=gone.png>` +
		`<p>fallback</p></object></body></html>`)
	fbBody := dFB.BoxKid(engM, dFB.BoxTree(engM), 0)
	fbObj := dFB.BoxKid(engM, fbBody, 0)
	check("before the resolve phase an object is replaced, so its fallback makes no box",
		fmt.Sprint(dFB.BoxAt(engM, fbObj, boxtree.BfCount())), "0")
	dFB.Resolve(engM)
	fbBody2 := dFB.BoxKid(engM, dFB.BoxTree(engM), 0)
	fbObj2 := dFB.BoxKid(engM, fbBody2, 0)
	check("and after it the fallback is a box, which is the whole point of a fallback",
		fmt.Sprint(dFB.BoxAt(engM, fbObj2, boxtree.BfCount())), "1")

	// THE LAYOUT FACTS, which is `who fills it` answered at last: the arenas
	// `rd-run` reads, filled from the cascade instead of by hand. D688 asked the
	// question and D824 measured that nothing anywhere answered it.
	//
	// THE ROWS ASK THE MAPPING AND NOT THE ARITHMETIC, which is where the bugs
	// are: whether a margin lands in the BLOCK slot or the INLINE one is a
	// question about the writing mode, and it is the only part of this pass that
	// a host could get wrong on its own -- the lengths come from `abs-length` and
	// the swap comes from `nome.geom`.
	// AND THE BOX IS FOUND BY WALKING and not by taking the last row, which is
	// what this did first: box order runs past the `<p>` to the INLINE box its
	// text makes, so `n-1` read a box with no element and every margin came back
	// nought. A row that asks about a box has to say WHICH box.
	lf := func(html string) (*port.Cells, *port.Cells, int32) {
		cfg := nomeapi.NewConfig()
		g := nomeapi.New(cfg)
		doc := g.Expand(html)
		facts, model := port.NewCells(), port.NewCells()
		doc.LayoutFacts(g, facts, model)
		// html > body > p
		root := doc.BoxTree(g)
		return facts, model, doc.BoxKid(g, doc.BoxKid(g, root, 0), 0)
	}
	// AND THE ROW IS READ THROUGH `bm-at` AND NOT A STRIDE OF MY OWN, which is
	// D823's lesson one gate along: `bm-push` delegates to the BOUNDED form and a
	// row is 16 cells, not the 10 its parameters suggest. A harness computing
	// `row*10+field` read every row after the first at the wrong offset, and the
	// failure looked like the mapping being wrong rather than the arithmetic.
	bmAt := blocklayout.BmAt
	// ONE BOX WITH FOUR DIFFERENT MARGINS, in the default mode: block-start is
	// the top and inline-start is the left.
	_, model1, n1 := lf(`<html><head><style>body{margin:0}` +
		`p{margin:1px 2px 3px 4px;height:10px}</style></head>` +
		`<body><p>x</p></body></html>`)
	check("the layout facts have a row per box",
		fmt.Sprint(n1 >= 0), "true")
	pRow := n1
	check("a margin lands in the block slot the writing mode says",
		fmt.Sprintf("%d %d %d %d", bmAt(model1, pRow, blocklayout.BmMarginBlockStart()),
			bmAt(model1, pRow, blocklayout.BmMarginBlockEnd()),
			bmAt(model1, pRow, blocklayout.BmMarginInlineStart()),
			bmAt(model1, pRow, blocklayout.BmMarginInlineEnd())),
		"64 192 256 128")
	// AND IN A VERTICAL MODE THE SAME DECLARATIONS LAND ELSEWHERE, which is the
	// row that proves the mapping is asked rather than assumed: `vertical-rl`
	// makes block-start the RIGHT and inline-start the TOP, so the same
	// `margin: 1px 2px 3px 4px` comes out in a different order.
	_, model2, n2 := lf(`<html><head><style>body{margin:0}` +
		`p{margin:1px 2px 3px 4px;height:10px;writing-mode:vertical-rl}` +
		`</style></head><body><p>x</p></body></html>`)
	pRow2 := n2
	check("and a vertical mode puts them somewhere else",
		fmt.Sprintf("%d %d %d %d", bmAt(model2, pRow2, blocklayout.BmMarginBlockStart()),
			bmAt(model2, pRow2, blocklayout.BmMarginBlockEnd()),
			bmAt(model2, pRow2, blocklayout.BmMarginInlineStart()),
			bmAt(model2, pRow2, blocklayout.BmMarginInlineEnd())),
		"128 256 64 192")
	// AN EDGE IS BORDER PLUS PADDING, added rather than kept apart.
	_, model3, n3 := lf(`<html><head><style>body{margin:0}` +
		`p{border-top:2px solid;padding-top:3px;height:10px}</style></head>` +
		`<body><p>x</p></body></html>`)
	check("an edge is the border and the padding together",
		fmt.Sprint(bmAt(model3, n3, blocklayout.BmEdgesBlockStart())), "320")
	// AND THE WIDTH IS THE COMPUTED ONE (D920): css-backgrounds-3 §3.1 makes it
	// nought when the side's style is `none` or `hidden`, which layout ignored
	// -- the painter refused such a side and the box was still laid out as wide
	// as its width -- and §3.2's `thin`, `medium` and `thick` are 1px, 3px and
	// 5px, which read as nought, so `border: solid` in its initial `medium`
	// was no border at all.
	edgeOf := func(css string) string {
		_, m, k := lf(`<html><head><style>body{margin:0}p{height:10px;` + css +
			`}</style></head><body><p>x</p></body></html>`)
		return fmt.Sprint(bmAt(m, k, blocklayout.BmEdgesBlockStart()))
	}
	check("a border whose style is none lays out no width",
		edgeOf(`border-top-width:10px;border-top-style:none;padding-top:3px`), "192")
	check("and one whose style is hidden none either",
		edgeOf(`border-top-width:10px;border-top-style:hidden`), "0")
	check("and thin, medium and thick are 1px, 3px and 5px",
		edgeOf(`border-top:thin solid`)+" "+edgeOf(`border-top:solid`)+" "+
			edgeOf(`border-top:thick solid`), "64 192 320")
	// AND `height: auto` IS `sz-auto` IN THE BLOCK SLOT, not a zero -- the two
	// are different documents and `af-push` carries a flag for the difference.
	_, model4, n4 := lf(`<html><head><style>body{margin:0}</style></head>` +
		`<body><p>x</p></body></html>`)
	check("and an auto height is auto and not zero",
		fmt.Sprint(bmAt(model4, n4, blocklayout.BmBlockSize()) == sizing.SzAuto()), "true")

	// AND THE FACTS ARENA IS READ TOO, which a surviving mutation asked for: every
	// row above reads the MODEL, so a host that filled the facts with nothing at
	// all would have passed. `nome.blocklayout`'s own comment is the reason this
	// matters more than coverage: `af-top-edge` is true exactly when
	// `bm-edges-block-start` is non-zero, `keeping them consistent is the host's
	// job`, and a host that let them disagree would get a box whose margins
	// collapse by one rule and whose size is computed by another.
	facts5, model5, p5 := lf(`<html><head><style>body{margin:0}` +
		`p{border-top:2px solid;padding-top:3px;height:10px}</style></head>` +
		`<body><p>x</p></body></html>`)
	check("the top-edge fact agrees with the block-start edge",
		fmt.Sprintf("%d %d", adjoin.AfAt(facts5, p5, adjoin.AfTopEdge()),
			bmAt(model5, p5, blocklayout.BmEdgesBlockStart())),
		"1 320")
	// AND A BOX WITH NO EDGE SAYS SO, which is the other half of the same
	// agreement -- one row asserting `1` could be a constant.
	facts6, model6, p6 := lf(`<html><head><style>body{margin:0}` +
		`p{height:10px}</style></head><body><p>x</p></body></html>`)
	check("and a box with no block-start edge says so in both arenas",
		fmt.Sprintf("%d %d", adjoin.AfAt(facts6, p6, adjoin.AfTopEdge()),
			bmAt(model6, p6, blocklayout.BmEdgesBlockStart())),
		"0 0")
	// AND `height-auto` IS A FACT AS WELL AS A SIZE, and the two must agree for
	// the same reason.
	facts7, _, p7 := lf(`<html><head><style>body{margin:0}</style></head>` +
		`<body><p>x</p></body></html>`)
	check("and an auto block size is a fact too",
		fmt.Sprint(adjoin.AfAt(facts7, p7, adjoin.AfHeightAuto())), "1")
	// AND THE ROOT BOX IS THE ONE `af-root` NAMES, which block layout needs
	// because the root's margins do not collapse out of the document.
	gR := nomeapi.New(nomeapi.NewConfig())
	dR := gR.Expand(`<html><body><p>x</p></body></html>`)
	factsR := port.NewCells()
	dR.LayoutFacts(gR, factsR, port.NewCells())
	check("and exactly the root box is marked as the root",
		fmt.Sprint(adjoin.AfAt(factsR, dR.BoxTree(gR), adjoin.AfRoot())), "1")
	// AND NO OTHER BOX IS, which is the half a surviving mutation asked for: a row
	// asserting `1` for the root passes just as well when EVERY box says 1, and I
	// had written the same warning two rows above about the edge and then not
	// taken it here.
	check("and no other box is",
		fmt.Sprint(adjoin.AfAt(factsR,
			dR.BoxKid(gR, dR.BoxTree(gR), 0), adjoin.AfRoot())), "0")

	// THE PROJECTION, which is SPEC 8's `project(doc, medium) -> Projection` and
	// SPEC 2.2's stage 2. THE LOOP IS THE HOST'S (D824), and these rows are the
	// first time it has run outside a law.
	pj := func(html string, first, next int32) *nomeapi.Projection {
		g := nomeapi.New(nomeapi.NewConfig())
		doc := g.Expand(html)
		return g.Project(doc, nomeapi.Medium{
			Inline: 12800, FirstRoom: first, NextRoom: next,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		})
	}
	// TWO ROUNDS IS THE FLOOR AND NOT ONE, because settling is a cycle of length
	// one: it takes two states to see it. A loop that stopped after round 0 would
	// answer the same pages having checked nothing.
	p1 := pj(`<html><head><style>body{margin:0}p{height:100px}</style></head>`+
		`<body><p>a</p></body></html>`, 6400, 6400)
	check("the projection loop settles", fmt.Sprint(p1.Settled()), "true")
	check("and it takes two rounds to see it", fmt.Sprint(p1.Rounds()), "2")
	check("and every box has a page", fmt.Sprint(p1.PageOf(0) >= 0), "true")
	// D1216: the 100px `p` starts below its 16px UA margin on a 100px page,
	// so css-break-3 5.3 fills page one with 84px of it and carries 16px to
	// a second page (Chrome does the same); before D1216 it overflowed whole.
	check("and the document is two pages", fmt.Sprint(p1.Pages()), "2")
	// AND A DOCUMENT TALLER THAN ITS PAGE TAKES MORE OF THEM, which is the row
	// that says the medium is read at all.
	//
	// `display: contents` ON THE BODY IS LOAD-BEARING AND NOT A TRICK. This slice
	// paginates by distributing the FLOW -- the root fragment's own children --
	// and `rd-run` says so: `the whole document is laid out at once and fg-fill
	// distributes the finished blocks. A round that handed layout a page's room
	// instead is P3.14's leaf.` In real HTML the root's one child is `body`, so a
	// nested document is ONE block to the fragmentainer and a block is not split.
	// `contents` lifts the paragraphs into the root's child list, which is what
	// makes them three blocks in the flow. The row below states the other half.
	p2 := pj(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;margin:0}</style></head>`+
		`<body><p>a</p><p>b</p><p>c</p></body></html>`, 6400, 6400)
	check("and three page-tall blocks in the flow take three pages",
		fmt.Sprint(p2.Pages()), "3")
	// AND A BOX ON A LATER PAGE SAYS SO, which is the state vector doing its job:
	// SPEC 2.2.1 compares the page of every box, so boxes on different pages is
	// what a round's answer IS.
	pages := map[int32]bool{}
	for b := int32(0); b < p2.Boxes(); b++ {
		if pg := p2.PageOf(b); pg >= 0 {
			pages[pg] = true
		}
	}
	check("and the boxes land on three different pages", fmt.Sprint(len(pages)),
		"3")
	// AND A BLOCK TALLER THAN THE PAGE IS SPLIT, which is the row D828 wrote as
	// the BOUNDARY -- `and a block taller than the page is not split by this
	// slice`, one page -- so that whoever landed the token loop would find it
	// asserted rather than described. It landed, and this is the row that changed:
	// the same three paragraphs nested inside a `body` that generates a box are
	// ONE block in the flow, and `rd-break` breaks it across three pages where
	// `fg-fill` could not.
	p3 := pj(`<html><head><style>body{margin:0}`+
		`p{height:100px;margin:0}</style></head>`+
		`<body><p>a</p><p>b</p><p>c</p></body></html>`, 6400, 6400)
	check("and a block taller than the page is split across pages",
		fmt.Sprint(p3.Pages()), "3")
	// AND THE FIRST PAGE MAY HAVE A ROOM OF ITS OWN, which is what the `sizes`
	// arena is for and which two surviving mutations asked for: every row until
	// now passed the same room twice, so a medium whose first page differs was
	// untested and the arena could have been dropped entirely. Three
	// hundred-pixel blocks in a first page that holds TWO and later pages that
	// hold one is two pages, where the same document in uniform pages is three.
	pFirst := pj(`<html><head><style>body{margin:0}`+
		`p{height:100px;margin:0}</style></head>`+
		`<body><p>a</p><p>b</p><p>c</p></body></html>`, 12800, 6400)
	check("and a first page with a room of its own takes fewer",
		fmt.Sprint(pFirst.Pages()), "2")
	// AND THE LATER PAGES MAY HOLD MORE THAN THE FIRST, which is the row that
	// pins WHICH room is the fallback: the one above cannot tell, because a first
	// page of two and a fallback of two give the same count as a first page of two
	// and a fallback of one. Five blocks, a first page holding ONE and later pages
	// holding TWO, is three pages -- and is five if the fallback is the first
	// page's room.
	pWide := pj(`<html><head><style>body{margin:0}`+
		`p{height:100px;margin:0}</style></head>`+
		`<body><p>a</p><p>b</p><p>c</p><p>d</p><p>e</p></body></html>`,
		6400, 12800)
	check("and later pages may hold more than the first",
		fmt.Sprint(pWide.Pages()), "3")
	// AND A VERTICAL DOCUMENT PAGINATES BY ITS `width`, which is the row a
	// surviving mutation asked for: `wm-horizontal-tb` is NOUGHT, so a projection
	// that dropped the medium's mode on the floor answered the same pages for
	// every row above. The same three paragraphs, sized by `width` rather than
	// `height` because the BLOCK axis is horizontal here -- and the mode has to
	// reach `rd-run` AND the cascade for that to be true, which is two different
	// facts meeting: the medium's mode is the PAGE's and `wm-of` is each
	// ELEMENT's.
	pv := func(html string) *nomeapi.Projection {
		g := nomeapi.New(nomeapi.NewConfig())
		doc := g.Expand(html)
		return g.Project(doc, nomeapi.Medium{
			Inline: 12800, FirstRoom: 6400, NextRoom: 6400,
			Mode: wm.WmVerticalRl(), Dir: wm.WmLtr(),
		})
	}
	check("and a vertical document paginates by its width",
		fmt.Sprint(pv(`<html><head><style>html{writing-mode:vertical-rl}`+
			`body{margin:0;display:contents}p{width:100px;margin:0}`+
			`</style></head><body><p>a</p><p>b</p><p>c</p></body></html>`).Pages()),
		"3")
	// AND THE SAME MARKUP IN A HORIZONTAL MODE IS ONE PAGE, because `width` is
	// not the block axis there and the height is auto. One row asserting three
	// could be three of anything.
	check("and the same markup laid out horizontally is one",
		fmt.Sprint(pj(`<html><head><style>body{margin:0;display:contents}`+
			`p{width:100px;margin:0}</style></head>`+
			`<body><p>a</p><p>b</p><p>c</p></body></html>`, 6400, 6400).Pages()),
		"1")
	// AND A BOX OUT OF RANGE IS -1 AND NOT A PANIC, which the vector's own rule
	// asks for: a box with no fragment has no page, and that is a value.
	check("and a box outside the vector has no page",
		fmt.Sprint(p1.PageOf(p1.Boxes())), "-1")

	// THE DISPLAY LIST, which is SPEC 2.3's `backend contract` and the first
	// thing in this engine that takes a DOCUMENT and answers DRAWING COMMANDS.
	// `nome.dlbuild`'s laws prove the walk over arenas written by hand; these
	// rows prove the WIRING, which no law can see: that the paint arena the host
	// builds is indexed the same way as the placement record and the colour
	// arena, and that the colours come from the cascade.
	dl := func(html string, page int32) (*port.Cells, *nomeapi.Projection) {
		g := nomeapi.New(nomeapi.NewConfig())
		doc := g.Expand(html)
		pr := g.Project(doc, nomeapi.Medium{
			Inline: 12800, FirstRoom: 6400, NextRoom: 6400,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		})
		tape := port.NewCells()
		pr.DisplayList(g, doc, page, tape)
		return tape, pr
	}
	// AND A VERTICAL PAGE IS NOT TRANSPOSED (D931): placements are PHYSICAL
	// points now, each link's logical offset converted in its parent's mode. A
	// `vertical-rl` page's second block sits to the LEFT of its first, where it
	// was drawn underneath it -- the block sum taken for a y.
	{
		g := nomeapi.New(nomeapi.NewConfig())
		doc := g.Expand(`<html><head><style>html{writing-mode:vertical-rl}` +
			`body{margin:0;display:contents}p{margin:0;width:20px;height:50px;background:#f00}` +
			`q{display:block;width:30px;height:60px;background:#00f}</style></head>` +
			`<body><p></p><q></q></body></html>`)
		pr := g.Project(doc, nomeapi.Medium{Inline: 12800, FirstRoom: 6400, NextRoom: 6400,
			Mode: wm.WmVerticalRl(), Dir: wm.WmLtr()})
		tape := port.NewCells()
		pr.DisplayList(g, doc, 0, tape)
		var spots []string
		for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
			pa := displaylist.DlFillPathAt(tape, at)
			spots = append(spots, fmt.Sprint(port.CellsAt(tape, pa+2), ",", port.CellsAt(tape, pa+3)))
		}
		check("a vertical-rl page puts its second block to the left of its first",
			strings.Join(spots, " "), "5120,0 3200,0")
	}
	// CSS 17.5.2.1 and 17.6.1: 200 - 3*4 = 188px of columns.
	// 40 + 60px consume 100px; the 88px surplus is 44px each.
	tableGeometry := func(css, body string) string {
		tape, _ := dl(`<html><head><style>body{margin:0;display:contents}table{margin:0}`+css+
			`</style></head><body>`+body+`</body></html>`, 0)
		var out []string
		for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
			if displaylist.DlOp(tape, at) != 1 {
				continue
			}
			colour := displaylist.DlFillColour(tape, at)
			if colour != -65536 && colour != -16776961 && colour != -16711936 {
				continue
			}
			p := displaylist.DlFillPathAt(tape, at)
			x, y := port.CellsAt(tape, p+2), port.CellsAt(tape, p+3)
			xmax, ymax := x, y
			for k := int32(1); k < 4; k++ {
				px, py := port.CellsAt(tape, p+2+k*2), port.CellsAt(tape, p+3+k*2)
				if px < x {
					x = px
				}
				if py < y {
					y = py
				}
				if px > xmax {
					xmax = px
				}
				if py > ymax {
					ymax = py
				}
			}
			out = append(out, fmt.Sprintf("%d:%d,%d,%d,%d", colour, x, y, xmax-x, ymax-y))
		}
		return strings.Join(out, " ")
	}
	// Flexbox 4 / Grid 6: item contents establish independent formatting
	// contexts. Child margins12+20px height+10=42px remain inside the item.
	const itemMargins = `.f{display:flex}.item{flex:1}#a,.a{height:20px;margin:12px 0 10px;background:red}#b{height:10px;background:blue}`
	const marginItem = `<div class=item><div id=a></div></div>`
	check("item margins: flex row retains child leading and trailing margins",tableGeometry(itemMargins,`<div class=f>`+marginItem+`</div><div id=b></div>`),"-65536:0,768,12800,1280 -16776961:0,2688,12800,640")
	check("item margins: column items do not leak adjoining child margins",tableGeometry(itemMargins+`.f{flex-direction:column}`,`<div class=f>`+marginItem+marginItem+`</div><div id=b></div>`),"-65536:0,768,12800,1280 -65536:0,3456,12800,1280 -16776961:0,5376,12800,640")
	check("item margins: grid items retain the same independent context",tableGeometry(itemMargins+`.f{display:grid}`,`<div class=f>`+marginItem+`</div><div id=b></div>`),"-65536:0,768,12800,1280 -16776961:0,2688,12800,640")
	check("item margins: outer item margins are additional to contained margins",tableGeometry(itemMargins+`.item{margin:5px 0 7px}`,`<div class=f>`+marginItem+`</div><div id=b></div>`),"-65536:0,1088,12800,1280 -16776961:0,3456,12800,640")
	check("item margins: display contents does not hide the flex item parent",tableGeometry(itemMargins,`<div class=f><div style="display:contents">`+marginItem+`</div></div><div id=b></div>`),"-65536:0,768,12800,1280 -16776961:0,2688,12800,640")
	check("item margins: ordinary block margins still collapse with their children",tableGeometry(itemMargins+`.item{margin:20px 0 30px}`,marginItem+`<div id=b></div>`),"-65536:0,1280,12800,1280 -16776961:0,4480,12800,640")
	// css-tables-3 3.9.3/3.9.3.2: excess follows max-content,
	// auto columns grow before constrained columns, percentages are a sizing
	// guess rather than an absolute min-content floor. Chrome 155 checked.
	check("production auto tables: excess follows max-content proportions",
		tableGeometry(`table{width:200px;border-spacing:0}td{padding:0;height:20px}#a{background:red}#b{background:blue}`,
			`<table><tr><td id=a><div style="width:20px"></div></td><td id=b><div style="width:60px"></div></td></tr></table>`),
		"-65536:0,0,3200,1280 -16776961:3200,0,9600,1280")
	check("production auto tables: unconstrained columns receive excess first",
		tableGeometry(`table{width:200px;border-spacing:0}td{padding:0;height:20px}#a{width:40px;background:red}#b{background:blue}`,
			`<table><tr><td id=a></td><td id=b><div style="width:20px"></div></td></tr></table>`),
		"-65536:0,0,2560,1280 -16776961:2560,0,10240,1280")
	check("production auto tables: percentage columns retain their preferred share",
		tableGeometry(`table{width:200px;border-spacing:0}td{padding:0;height:20px}#a{width:25%;background:red}#b{background:blue}`,
			`<table><tr><td id=a><div style="width:20px"></div></td><td id=b><div style="width:60px"></div></td></tr></table>`),
		"-65536:0,0,3200,1280 -16776961:3200,0,9600,1280")
	check("production auto tables: spanning content grows columns proportionally",
		tableGeometry(`table{width:200px;border-spacing:0}td{padding:0;height:20px}#a{background:red}#b{background:blue}`,
			`<table><tr><td id=a><div style="width:20px"></div></td><td id=b><div style="width:60px"></div></td></tr><tr><td colspan=2><div style="width:160px"></div></td></tr></table>`),
		"-65536:0,0,3200,1280 -16776961:3200,0,9600,1280")
	check("production tables: fixed columns include separate spacing and caption height",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:4px 6px}caption{height:10px}td{padding:3px;border:1px solid black}#a{height:20px;background:red}#b{height:30px;background:blue}`,
			`<table><caption>caption</caption><colgroup><col style="width:40px"><col style="width:60px"></colgroup><tr><td id=a></td><td id=b></td></tr></table>`),
		"-65536:256,1024,5376,2432 -16776961:5888,1024,6656,2432")
	check("production tables: rowspan deficit is shared across the rows it spans",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:0}td{padding:0;height:20px}#a{height:60px;background:red}#b{background:blue}#c{height:30px;background:lime}`,
			`<table><tr><td id=a rowspan=2></td><td id=b></td></tr><tr><td id=c></td></tr></table>`),
		"-65536:0,0,6400,3840 -16776961:6400,0,6400,1600 -16711936:6400,1600,6400,2240")
	check("production tables: colspan occupies both fixed columns",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:0}td{padding:0;height:20px}#a{background:red}#b{background:blue}`,
			`<table><tr><td id=a colspan=2></td></tr><tr><td id=b></td><td></td></tr></table>`),
		"-65536:0,0,12800,1280 -16776961:0,1280,6400,1280")
	check("production tables: anonymous rows use the same production grid",
		tableGeometry(`.t{display:table;table-layout:fixed;width:200px;border-spacing:0}.c{display:table-cell;width:50px;height:20px}#a{background:red}#b{background:blue}`,
			`<div class=t><div class=c id=a></div><div class=c id=b></div></div>`),
		"-65536:0,0,6400,1280 -16776961:6400,0,6400,1280")
	check("production tables: collapsed shared edge is the wider candidate, painted once",
		tableGeometry(`table{table-layout:fixed;width:200px;border-collapse:collapse}td{width:50%;height:20px;padding:3px;border:1px solid black}#a{border-right:5px solid lime}#b{border-left:3px double blue}`,
			`<table><tr><td id=a></td><td id=b></td></tr></table>`),
		"-16711936:6240,32,320,1728")
	check("production tables: hidden suppresses every competing collapsed edge",
		tableGeometry(`table{table-layout:fixed;width:200px;border-collapse:collapse}td{height:20px;padding:3px;border:0}#a{border-right:9px solid lime}#b{border-left:1px hidden}`,
			`<table><tr><td id=a></td><td id=b></td></tr></table>`), "")
	check("production tables: empty-cells hide suppresses an empty separate cell",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:0}td{height:20px;padding:0;background:lime;empty-cells:hide}`,
			`<table><tr><td> </td></tr></table>`), "")
	check("production tables: RTL collapsed ties prefer the physically right cell",
		tableGeometry(`table{direction:rtl;table-layout:fixed;width:200px;border-collapse:collapse}td{height:20px;padding:0;border:0}#a{border-left:2px solid red}#b{border-right:2px solid blue}`,
			`<table><tr><td id=a></td><td id=b></td></tr></table>`), "-65536:6336,0,128,1280")
	check("production tables: rowspan zero ends at its row group before the footer",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:0}td{height:20px;padding:0}`,
			`<table><tbody><tr><td rowspan=0 style="height:60px;background:red"></td><td style="background:blue"></td></tr><tr><td style="background:blue"></td></tr></tbody><tfoot><tr><td colspan=2 style="background:lime"></td></tr></tfoot></table>`),
		"-65536:0,0,6400,3840 -16776961:6400,0,6400,1920 -16776961:6400,1920,6400,1920 -16711936:0,3840,12800,1280")
	// CSS Break 3 class-A row boundaries, D325's atomic progress rule.
	pagedTableGeometry := func(css, body string) string {
		g := nomeapi.New(nomeapi.NewConfig())
		doc := g.Expand(`<html><head><style>body{margin:0;display:contents}table{margin:0;width:200px;table-layout:fixed;border-spacing:0}td{height:40px;padding:0}tr{break-inside:avoid}` + css + `</style></head><body>` + body + `</body></html>`)
		pr := g.Project(doc, nomeapi.Medium{Inline: 12800, FirstRoom: 6400, NextRoom: 6400, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})
		out := []string{fmt.Sprint(pr.Pages())}
		for page := int32(0); page < pr.Pages(); page++ {
			tape := port.NewCells()
			pr.DisplayList(g, doc, page, tape)
			for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
				if displaylist.DlOp(tape, at) != 1 {
					continue
				}
				colour := displaylist.DlFillColour(tape, at)
				if colour != -65536 && colour != -16776961 && colour != -16711936 {
					continue
				}
				pa := displaylist.DlFillPathAt(tape, at)
				x, y := port.CellsAt(tape, pa+2), port.CellsAt(tape, pa+3)
				out = append(out, fmt.Sprintf("%d:%d:%d,%d,%d,%d", page, colour, x, y, port.CellsAt(tape, pa+6)-x, port.CellsAt(tape, pa+7)-y))
			}
		}
		return strings.Join(out, " ")
	}
	fiveTableRows := `<div style="height:30px"></div><table><caption style="height:10px"></caption><tbody><tr><td style="background:red"></td></tr><tr><td style="background:blue"></td></tr><tr><td style="background:blue"></td></tr><tr><td style="background:blue"></td></tr><tr><td style="background:blue"></td></tr></tbody></table>`
	check("production tables: a caption and partial first page leave atomic rows for later pages",
		pagedTableGeometry("", fiveTableRows),
		"3 0:-65536:0,2560,12800,2560 1:-16776961:0,0,12800,2560 1:-16776961:0,2560,12800,2560 2:-16776961:0,0,12800,2560 2:-16776961:0,2560,12800,2560")
	check("production tables: orphans and widows never count rows",
		pagedTableGeometry(`tr{orphans:999;widows:999}`, fiveTableRows), pagedTableGeometry("", fiveTableRows))
	check("production tables: a forced break between rows starts a page",
		pagedTableGeometry(`td{height:20px}`, `<table><tbody><tr><td style="background:red"></td></tr><tr style="break-before:page"><td style="background:blue"></td></tr></tbody></table>`),
		"2 0:-65536:0,0,12800,1280 1:-16776961:0,0,12800,1280")
	check("production tables: a row's spread break preserves the physical side",
		pagedTableGeometry(`td{height:20px}`, `<table><tbody><tr><td style="background:red"></td></tr><tr style="break-before:right"><td style="background:blue"></td></tr></tbody></table>`),
		"3 0:-65536:0,0,12800,1280 2:-16776961:0,0,12800,1280")
	check("production tables: an oversized rowspan band makes progress without losing its next row",
		pagedTableGeometry(`td{height:20px}`, `<table><tbody><tr><td rowspan=2 style="height:120px;background:red"></td><td style="background:blue"></td></tr><tr><td style="background:lime"></td></tr><tr><td colspan=2 style="height:40px;background:blue"></td></tr></tbody></table>`),
		"2 0:-65536:0,0,6400,7680 0:-16776961:6400,0,6400,3840 0:-16711936:6400,3840,6400,3840 1:-16776961:0,0,12800,2560")
	// CSS 17.5.1 assigns spanning cells to their row/column of origin,
	// rather than to every donor rectangle their geometry intersects.
	check("production tables: a column background covers its originating colspan",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:0}td{height:20px;padding:0}`,
			`<table><colgroup><col style="background:red"><col style="background:blue"></colgroup><tr><td colspan=2></td></tr><tr><td></td><td></td></tr></table>`),
		"-65536:0,0,12800,1280 -65536:0,1280,6400,1280 -16776961:6400,1280,6400,1280")
	check("production tables: a row background covers its originating rowspan",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:0}td{height:20px;padding:0}`,
			`<table><tr style="background:red"><td rowspan=2 style="height:40px"></td><td></td></tr><tr style="background:blue"><td></td></tr></table>`),
		"-65536:0,0,6400,2560 -65536:6400,0,6400,1280 -16776961:6400,1280,6400,1280")
	check("production tables: empty hidden cells expose the table through all upper layers",
		tableGeometry(`table{table-layout:fixed;width:200px;border-spacing:0;background:lime}td{height:20px;padding:0;empty-cells:hide}`,
			`<table><col style="background:red"><tbody style="background:blue"><tr style="background:red"><td> </td></tr></tbody></table>`),
		"-16711936:0,0,12800,1280")
	framedRows := `<table><thead><tr><td style="background:red"></td></tr></thead><tbody><tr><td style="background:lime"></td></tr><tr><td style="background:lime"></td></tr><tr><td style="background:lime"></td></tr></tbody><tfoot><tr><td style="background:blue"></td></tr></tfoot></table>`
	frameCSS := `thead td,tfoot td{height:20px}tbody td{height:35px}`
	check("production tables: the complete header/footer frame is reserved on every page",
		pagedTableGeometry(frameCSS, framedRows),
		"3 0:-65536:0,0,12800,1280 0:-16711936:0,1280,12800,2240 0:-16776961:0,3520,12800,1280 1:-65536:0,0,12800,1280 1:-16711936:0,1280,12800,2240 1:-16776961:0,3520,12800,1280 2:-65536:0,0,12800,1280 2:-16711936:0,1280,12800,2240 2:-16776961:0,3520,12800,1280")
	check("production tables: an oversized repeated frame still takes a body row",
		pagedTableGeometry(`thead td{height:70px}tfoot td{height:50px}tbody td{height:35px}`,
			strings.Replace(framedRows, `<tr><td style="background:lime"></td></tr>`, "", 1)),
		"2 0:-65536:0,0,12800,4480 0:-16711936:0,4480,12800,2240 0:-16776961:0,6720,12800,3200 1:-65536:0,0,12800,4480 1:-16711936:0,4480,12800,2240 1:-16776961:0,6720,12800,3200")
	check("production tables: header/footer-only tables produce one fragment",
		pagedTableGeometry(`thead td,tfoot td{height:20px}`, `<table><thead><tr><td style="background:red"></td></tr></thead><tfoot><tr><td style="background:blue"></td></tr></tfoot></table>`),
		"1 0:-65536:0,0,12800,1280 0:-16776961:0,1280,12800,1280")
	{
		secondGroups := `<table><thead><tr><td style="background:red;height:20px"></td></tr></thead><thead><tr><td style="background:lime;height:20px"></td></tr></thead><tbody><tr><td></td></tr><tr><td></td></tr><tr><td></td></tr></tbody><tfoot><tr><td style="background:blue;height:20px"></td></tr></tfoot><tfoot><tr><td style="background:lime;height:20px"></td></tr></tfoot></table>`
		answer := pagedTableGeometry(`tbody td{height:35px}`, secondGroups)
		check("production tables: only the first header/footer groups repeat", fmt.Sprintf("%s %d %d %d", strings.Fields(answer)[0], strings.Count(answer, ":-65536:"), strings.Count(answer, ":-16776961:"), strings.Count(answer, ":-16711936:")), "3 3 3 2")
		bottomCaption := strings.Replace(framedRows, "<table>", `<table><caption style="caption-side:bottom;height:10px;background:red"></caption>`, 1)
		bottomCaption = strings.Replace(bottomCaption, `<td style="background:red">`, `<td>`, 1)
		answer = pagedTableGeometry(frameCSS, bottomCaption)
		check("production tables: a bottom caption appears once after the final footer", fmt.Sprint(strings.Count(answer, ":-65536:") == 1 && strings.Contains(answer, "2:-65536:0,4800,12800,640")), "true")
	}
	check("production tables: an authored table height distributes surplus above row minima",
		tableGeometry(`table{table-layout:fixed;width:200px;height:70px;border-spacing:0}td{height:20px;padding:0}`,
			`<table><tr><td style="background:red"></td></tr><tr><td style="background:blue"></td></tr></table>`),
		"-65536:0,0,12800,2240 -16776961:0,2240,12800,2240")
	check("production tables: a colspan-only collapsed grid paints its whole top border",
		tableGeometry(`table{table-layout:fixed;width:200px;border-collapse:collapse}td{height:20px;padding:0;border-top:2px solid lime}`,
			`<table><tr><td colspan=2></td></tr></table>`),
		"-16711936:0,0,6400,128 -16711936:6400,0,6400,128")
	{
		// On page two the header's 4px lime edge meets the second body's
		// 2px blue edge. The absent first body's 8px red edge cannot win.
		answer := pagedTableGeometry(`table{border-collapse:collapse}thead td{height:20px;border-bottom:4px solid lime}tbody td{height:60px}tbody tr:first-child td{border-bottom:8px solid red}tbody tr:last-child td{border-top:2px solid blue}`,
			`<table><thead><tr><td></td></tr></thead><tbody><tr><td></td></tr><tr><td></td></tr></tbody></table>`)
		check("production tables: collapsed edges use the rows adjacent on each page", fmt.Sprint(strings.Count(answer, ":-16711936:") == 2 && strings.Contains(answer, "0:-65536:") && !strings.Contains(answer, "1:-65536:") && !strings.Contains(answer, ":-16776961:")), "true")
	}
	// D1168: CSS Color 4 14.2.2; independent floating spec oracle RGB bytes.
	{
		for _, tc := range []struct{css,want string}{
			{"lab(50% 0 0)","119 119 119 255"},
			{"lch(60% 40 30)","207 119 111 255"},
			{"oklab(.6 .1 -.05)","168 102 156 255"},
			{"oklch(.65 .15 40)","217 106 66 255"},
			{"color(srgb .2 .4 .6)","51 102 153 255"},
			{"color(srgb-linear .2 .4 .6)","124 170 203 255"},
			{"color(display-p3 .2 .4 .6)","27 104 157 255"},
			{"color(display-p3-linear .2 .4 .6)","110 171 207 255"},
			{"color(a98-rgb .2 .4 .6)","0 102 156 255"},
			{"color(prophoto-rgb .2 .4 .6)","0 122 144 255"},
			{"color(rec2020 .2 .4 .6)","0 96 136 255"},
			{"color(xyz-d50 .2 .4 .6)","0 189 201 255"},
			{"color(xyz-d65 .2 .4 .6)","0 188 185 255"},
			{"color-mix(in srgb,red,blue)","128 0 128 255"},
			{"color(display-p3 1 0 0)","255 11 12 255"},
			{"color(display-p3 0 1 0)","0 251 41 255"},
			{"color(display-p3 1 1 0)","254 255 0 255"},
			{"color(srgb 1.3 .2 -.1)","255 142 118 255"},
			{"oklch(.76 .27 60)","255 140 0 255"},
			{"oklab(1 .2 .1)","255 255 255 255"},
			{"oklab(0 .2 .1)","0 0 0 255"},
			{"color-mix(in oklab,red,blue)","140 83 162 255"},
			{"color(srgb .2 .4 .6 / .25)","51 102 153 63"},
			{"color-mix(in srgb,red 20%,blue 20%)","128 0 128 102"},
		}{
			tape,_:=dl(`<html><style>body{margin:0;display:contents}p{margin:0;width:100px;height:40px;background-color:`+tc.css+`}</style><body><p></p></body></html>`,0)
			got:="no paint"
			if displaylist.DlCount(tape)==1 {word:=uint32(displaylist.DlFillColour(tape,0));got=fmt.Sprintf("%d %d %d %d",(word>>16)&255,(word>>8)&255,word&255,word>>24)}
			check("modern paint: "+tc.css,got,tc.want)
		}
	}

	// Modern colors also reach currentColor borders and SVG solid paint.
	{
		ct,_:=dl(`<html><style>body{margin:0;display:contents}p{margin:0;width:100px;height:40px;color:oklab(.6 .1 -.05);border-top:2px solid currentColor}</style><body><p></p></body></html>`,0)
		got:="no paint"
		if displaylist.DlCount(ct)==1 {w:=uint32(displaylist.DlFillColour(ct,0));got=fmt.Sprintf("%d %d %d %d",(w>>16)&255,(w>>8)&255,w&255,w>>24)}
		check("modern paint: currentColor border",got,"168 102 156 255")
		modernMedium:=nomeapi.Medium{Inline:12800,FirstRoom:12800,NextRoom:12800,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()}
		for _,tc:=range []struct{name,modern,legacy string}{
			{"SVG Lab fill",`fill="lab(50% 0 0)"`,`fill="rgb(119 119 119)"`},
			{"SVG P3 stroke",`fill="none" stroke="color(display-p3 0 1 0)" stroke-width="4"`,`fill="none" stroke="rgb(0 251 41)" stroke-width="4"`},
			{"SVG alpha fill",`fill="color(srgb .2 .4 .6 / .25)"`,`fill="rgb(51 102 153 / .25)"`},
		}{
			svgFrame:=func(paint string)string{return `<html><style>body{margin:0}svg{display:block}</style><body><svg xmlns="http://www.w3.org/2000/svg" width="100" height="80"><rect x="4" y="4" width="90" height="70" `+paint+`/></svg></body></html>`}
			se:=nomeapi.New(nomeapi.NewConfig())
			modernPDF,legacyPDF:=se.Render(svgFrame(tc.modern),modernMedium),se.Render(svgFrame(tc.legacy),modernMedium)
			check("modern paint: nonempty "+tc.name,fmt.Sprint(bytes.HasPrefix(legacyPDF,[]byte("%PDF-")) && bytes.Contains(legacyPDF,[]byte("/Subtype /Form"))),"true")
			check("modern paint: "+tc.name,fmt.Sprint(bytes.Equal(modernPDF,legacyPDF)),"true")
		}
	}

	bgHTML := `<html><head><style>body{margin:0;display:contents}` +
		`p{height:100px;width:200px;margin:0;background-color:#ff0000}` +
		`</style></head><body><p>a</p></body></html>`
	tape1, _ := dl(bgHTML, 0)
	check("a background becomes a fill command",
		fmt.Sprint(displaylist.DlCount(tape1)), "1")
	check("and the tape walks to its end",
		fmt.Sprint(displaylist.DlWalkable(tape1)), "1")
	check("and it is a fill",
		fmt.Sprint(displaylist.DlOp(tape1, 0)), "1")
	// AND THE COLOUR IS THE CASCADE'S, packed `0xAARRGGBB` -- which is the row
	// that says the host read the declaration rather than inventing a colour.
	// `#ff0000` opaque is -65536 as a signed 32-bit word.
	check("and the colour is the one the cascade computed",
		fmt.Sprint(displaylist.DlFillColour(tape1, 0)), "-65536")
	check("and the space is sRGB",
		fmt.Sprint(displaylist.DlFillSpace(tape1, 0)), "0")
	// AND THE RECTANGLE IS THE FRAGMENT'S, which is the join: the path is one
	// ring of four points, and the third is the far corner -- so `x2 - x0` is the
	// width and `y2 - y0` the height. 200px and 100px at 64 LayoutUnits to the
	// pixel.
	pathAt := displaylist.DlFillPathAt(tape1, 0)
	x0 := port.CellsAt(tape1, pathAt+2)
	y0 := port.CellsAt(tape1, pathAt+3)
	x2 := port.CellsAt(tape1, pathAt+6)
	y2 := port.CellsAt(tape1, pathAt+7)
	check("and the rectangle is the fragment's width",
		fmt.Sprint(x2-x0), "12800")
	check("and its height", fmt.Sprint(y2-y0), "6400")
	// AND A BOX THAT DECLARED NO BACKGROUND IS NOT A COMMAND, which is
	// `bg-none` doing its job all the way from the cascade: every one of these
	// documents has an `html`, a `body` and a `p`, so a producer that painted
	// every box would write three.
	tapeNone, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;margin:0}</style></head>`+
		`<body><p>a</p></body></html>`, 0)
	check("and a document with no background paints nothing",
		fmt.Sprint(displaylist.DlCount(tapeNone)), "0")
	// AND `transparent` IS NOT A COMMAND EITHER, which is the resolution this
	// host makes and which the arena alone could not: `background-color`'s
	// initial value IS `transparent`, so a fill of it would be a command on
	// every box in every document.
	tapeClear, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;margin:0;background-color:transparent}</style></head>`+
		`<body><p>a</p></body></html>`, 0)
	check("and a transparent background paints nothing",
		fmt.Sprint(displaylist.DlCount(tapeClear)), "0")
	// AND ONE ORDER SERVES EVERY PAGE, which is `db-page`'s whole claim and the
	// row that needs a real document to say it: three page-tall paragraphs, each
	// with a background of its own, land one per page -- so each page paints ONE
	// fill and the three are different colours.
	threeHTML := `<html><head><style>body{margin:0;display:contents}` +
		`p{height:100px;margin:0}` +
		`p:nth-child(1){background-color:#ff0000}` +
		`p:nth-child(2){background-color:#00ff00}` +
		`p:nth-child(3){background-color:#0000ff}</style></head>` +
		`<body><p>a</p><p>b</p><p>c</p></body></html>`
	t0, pr3 := dl(threeHTML, 0)
	t1, _ := dl(threeHTML, 1)
	t2, _ := dl(threeHTML, 2)
	check("and three backgrounds on three pages are three pages",
		fmt.Sprint(pr3.Pages()), "3")
	check("and each page paints exactly one of them",
		fmt.Sprint(displaylist.DlCount(t0))+" "+
			fmt.Sprint(displaylist.DlCount(t1))+" "+
			fmt.Sprint(displaylist.DlCount(t2)), "1 1 1")
	// AND IT PAINTS THE ONE THAT IS ON IT, which is the row that would catch a
	// page filter that answered the first placement whatever page it asked for.
	check("and the colour on each page is that page's box",
		fmt.Sprint(displaylist.DlFillColour(t0, 0))+" "+
			fmt.Sprint(displaylist.DlFillColour(t1, 0))+" "+
			fmt.Sprint(displaylist.DlFillColour(t2, 0)),
		"-65536 -16711936 -16776961")
	// AND A PAGE NOBODY REACHED PAINTS NOTHING, rather than reading off the end
	// of the placement record.
	tapeGone, _ := dl(bgHTML, 7)
	check("and a page no fragment reached paints nothing",
		fmt.Sprint(displaylist.DlCount(tapeGone)), "0")
	// AND A VERTICAL DOCUMENT SWAPS THE AXES, which is the conversion `gm-width`
	// does and which `horizontal-tb` cannot discriminate -- the same finding
	// D834's law recorded, here against a real document. The same 200 by 100
	// paragraph in `vertical-rl` is 100 wide and 200 tall.
	gv := nomeapi.New(nomeapi.NewConfig())
	dv := gv.Expand(`<html><head><style>html{writing-mode:vertical-rl}` +
		`body{margin:0;display:contents}` +
		`p{height:100px;width:200px;margin:0;background-color:#ff0000}` +
		`</style></head><body><p>a</p></body></html>`)
	pv2 := gv.Project(dv, nomeapi.Medium{
		Inline: 12800, FirstRoom: 25600, NextRoom: 25600,
		Mode: wm.WmVerticalRl(), Dir: wm.WmLtr(),
	})
	tapeV := port.NewCells()
	pv2.DisplayList(gv, dv, 0, tapeV)
	check("and a vertical document's fill swaps its axes",
		fmt.Sprint(displaylist.DlCount(tapeV)), "1")
	vAt := displaylist.DlFillPathAt(tapeV, 0)
	check("and it is as wide as its block size",
		fmt.Sprint(port.CellsAt(tapeV, vAt+6)-port.CellsAt(tapeV, vAt+2)),
		"12800")
	check("and as tall as its inline size",
		fmt.Sprint(port.CellsAt(tapeV, vAt+7)-port.CellsAt(tapeV, vAt+3)),
		"6400")

	// AND BORDERS, which is the second phase the producer answers and the first
	// whose geometry is not a rectangle. `nome.border` has answered the four
	// bands since D406; what was missing was the caller and the arena.
	bdHTML := `<html><head><style>body{margin:0;display:contents}` +
		`p{height:100px;width:200px;margin:0;` +
		`border-top:1px solid #ff0000;border-right:2px solid #00ff00;` +
		`border-bottom:3px solid #0000ff;border-left:4px solid #ffffff}` +
		`</style></head><body><p>a</p></body></html>`
	tapeBd, _ := dl(bdHTML, 0)
	check("a border becomes four bands", fmt.Sprint(displaylist.DlCount(tapeBd)),
		"4")
	check("and the tape walks", fmt.Sprint(displaylist.DlWalkable(tapeBd)), "1")
	check("and the first band is the top's colour",
		fmt.Sprint(displaylist.DlFillColour(tapeBd, 0)), "-65536")
	// AND THE BAND IS A TRAPEZIUM AND NOT A RECTANGLE, which is §4.4's whole
	// content: the top band's inner edge is cut by the LEFT and RIGHT widths.
	//
	// AND `width: 200px` IS THE CONTENT BOX, which is what `box-sizing`'s initial
	// value means and which this row got wrong first: the band is drawn on the
	// BORDER box, so 200px of content with a 4px left and a 2px right is 206px
	// across -- 13184 LayoutUnits. The inner edge then runs from 256 (the left
	// width) to 13056 (the right width back from the far edge). Expecting 12800
	// was expecting the fragment to be the content box, and the fragment is not.
	bdAt := displaylist.DlFillPathAt(tapeBd, 0)
	// THE FOUR POINTS START TWO PAST `DlFillPathAt`, which names the RING COUNT
	// -- so the outer edge is points 0 and 1 and the inner edge is points 2 and
	// 3, in the order `bd-side` says a painter would walk them.
	check("and its outer edge runs the whole border box",
		fmt.Sprint(port.CellsAt(tapeBd, bdAt+4)-port.CellsAt(tapeBd, bdAt+2)),
		"13184")
	check("and its inner edge is cut by the sides that touch it",
		fmt.Sprint(port.CellsAt(tapeBd, bdAt+6))+" "+
			fmt.Sprint(port.CellsAt(tapeBd, bdAt+8)), "13056 256")
	check("and it is as deep as the top width",
		fmt.Sprint(port.CellsAt(tapeBd, bdAt+7)), "64")
	// AND `currentcolor` IS THE INITIAL VALUE OF `border-*-color`, so a border
	// with no colour named takes the element's own `color` -- which is the row
	// that says the host resolves it rather than reporting none. A border that
	// did not would be a border that almost never painted.
	tapeCur, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;margin:0;color:#00ff00;border:1px solid}`+
		`</style></head><body><p>a</p></body></html>`, 0)
	check("and a border with no colour takes the element's own",
		fmt.Sprint(displaylist.DlCount(tapeCur))+" "+
			fmt.Sprint(displaylist.DlFillColour(tapeCur, 0)), "4 -16711936")
	// AND A STYLE OF `none` PAINTS NOTHING, which is §3.2's used width of nought
	// -- and `border-width` defaults to `medium`, so a `border-color` alone is
	// not a border.
	tapeNoStyle, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;margin:0;border-color:#ff0000}`+
		`</style></head><body><p>a</p></body></html>`, 0)
	check("and a border with no style paints nothing",
		fmt.Sprint(displaylist.DlCount(tapeNoStyle)), "0")
	// AND A STYLE WITH NO WIDTH IS `medium`, 3px (D920) -- the commonest
	// border there is, and until then it painted nothing.
	tapeMedium, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;width:200px;margin:0;border:solid #ff0000}`+
		`</style></head><body><p>a</p></body></html>`, 0)
	// AND THE STYLES WITH PARTS (D921): a `double` side is two lines, a
	// `groove` two halves in two shades, an `inset` one band in the dark shade
	// on top. Only `dotted` and `dashed` are still not walked.
	bordered := func(style string) *port.Cells {
		t, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
			`p{height:100px;width:200px;margin:0;border:6px `+style+` #804020}`+
			`</style></head><body><p>a</p></body></html>`, 0)
		return t
	}
	dbl, grv, ins := bordered("double"), bordered("groove"), bordered("inset")
	check("a double border is eight lines and a groove eight halves",
		fmt.Sprint(displaylist.DlCount(dbl), displaylist.DlCount(grv)), "8 8")
	// AND `dotted` AND `dashed` ARE RUNS (D922): each side a clip of its band,
	// its marks, and the unclip. The box is 212px by 112px at 6px: dashes of
	// 12px, twelve across and seven down; dots of 6px, eighteen and ten.
	// D1214: the 112px box is taller than `dl`'s 100px page, so page one
	// holds its first 100px fragment (css-break-3 4.4) rather than the whole
	// box overflowing: each vertical side is 12px shorter, one dash or one
	// dot fewer a side.
	dsh, dtt := bordered("dashed"), bordered("dotted")
	check("a dashed border is four runs of dashes in their bands",
		fmt.Sprint(displaylist.DlCount(dsh), displaylist.DlOp(dsh, 0) == displaylist.DlClipPush()),
		"44 true")
	check("and a dotted one four runs of round dots",
		fmt.Sprint(displaylist.DlCount(dtt)), "62")
	check("and an inset border is four bands, dark on top and lit below",
		fmt.Sprint(displaylist.DlCount(ins), displaylist.DlFillColour(ins, 0),
			displaylist.DlFillColour(ins, displaylist.DlNext(ins, displaylist.DlNext(ins, 0)))),
		"4 -12574704 -8372192")
	// AND `border-radius` ROUNDS BOTH (D924): no host read it, so every box was
	// square. The background is four flattened quarters of seventeen points, a
	// 10px radius is 640 units from the corner, `/` sets the vertical radius
	// apart from the horizontal, and a percentage is of the side it runs along.
	roundTape := func(css string) *port.Cells {
		t, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
			`p{height:100px;width:200px;margin:0;background:#00ff00;`+css+`}`+
			`</style></head><body><p>a</p></body></html>`, 0)
		return t
	}
	firstPoints := func(t *port.Cells) string {
		at := displaylist.DlFillPathAt(t, 0)
		if port.CellsLen(t) < at+36 {
			return fmt.Sprint("square ", port.CellsAt(t, at+1))
		}
		return fmt.Sprint(port.CellsAt(t, at+1), port.CellsAt(t, at+2), port.CellsAt(t, at+3),
			port.CellsAt(t, at+34), port.CellsAt(t, at+35))
	}
	check("a round box's background is four quarter ellipses",
		firstPoints(roundTape(`border-radius:10px`)), "68 0 640 640 0")
	check("and a slash sets the vertical radii apart",
		firstPoints(roundTape(`border-radius:10px / 20px`)), "68 0 1280 640 0")
	check("and a percentage is of the side it runs along",
		firstPoints(roundTape(`border-radius:50%`)), "68 0 3200 6400 0")
	check("and a round border's bands are round",
		fmt.Sprint(displaylist.DlCount(roundTape(`border:4px solid #000;border-radius:20px`)) == 5,
			port.CellsAt(roundTape(`border:4px solid #000;border-radius:20px`),
				displaylist.DlFillPathAt(roundTape(`border:4px solid #000;border-radius:20px`),
					displaylist.DlNext(roundTape(`border:4px solid #000;border-radius:20px`), 0))+1) > 4),
		"true true")
	check("and a border with no width is medium",
		fmt.Sprint(displaylist.DlCount(tapeMedium))+" "+
			fmt.Sprint(port.CellsAt(tapeMedium, displaylist.DlFillPathAt(tapeMedium, 0)+7)),
		"4 192")
	// AND A `none` SIDE DOES NOT CUT ITS NEIGHBOUR'S MITRE, which is the half the
	// row above cannot see: `bs-paints` already refuses a `none` side, so the
	// WIDTH of such a side only shows up in the shape of the sides that touch it.
	// `bd-side` cuts the top band's ends by the left and right widths, so a
	// `border-left-width: 20px` that survived its `border-left-style: none` would
	// pull the top band's inner edge 1280 units in from a corner that has nothing
	// there. A surviving mutation asked for this row by name.
	tapeMitre, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;width:200px;margin:0;border-top:10px solid #ff0000;`+
		`border-left-width:20px;border-left-style:none}`+
		`</style></head><body><p>a</p></body></html>`, 0)
	check("and a `none` side does not cut its neighbour's mitre",
		fmt.Sprint(displaylist.DlCount(tapeMitre)), "1")
	mAt := displaylist.DlFillPathAt(tapeMitre, 0)
	check("so the top band reaches the corner",
		fmt.Sprint(port.CellsAt(tapeMitre, mAt+8)), "0")
	// AND A `dashed` SIDE IS A RUN AND A `solid` ONE BESIDE IT STILL A BAND
	// (D922): three dashed sides and a solid left are three clipped runs and,
	// last, one fill.
	tapeDash, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;margin:0;border:1px dashed #ff0000;`+
		`border-left-style:solid}`+
		`</style></head><body><p>a</p></body></html>`, 0)
	lastDash := int32(0)
	for at := int32(0); at < port.CellsLen(tapeDash); at = displaylist.DlNext(tapeDash, at) {
		lastDash = at
	}
	check("and a dashed side is a run beside a solid band",
		fmt.Sprint(displaylist.DlOp(tapeDash, 0) == displaylist.DlClipPush(),
			displaylist.DlOp(tapeDash, lastDash) == displaylist.DlFill()), "true true")
	// AND A BACKGROUND AND A BORDER ARE BOTH PAINTED, IN THAT ORDER, which is
	// Appendix E's step 2 before its step 4 -- and the row that says the two
	// phases share one walk rather than being two producers.
	tapeBoth, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`p{height:100px;margin:0;background-color:#ff0000;`+
		`border:1px solid #0000ff}`+
		`</style></head><body><p>a</p></body></html>`, 0)
	check("and a background and a border are five commands",
		fmt.Sprint(displaylist.DlCount(tapeBoth)), "5")
	check("with the background first",
		fmt.Sprint(displaylist.DlFillColour(tapeBoth, 0)), "-65536")
	check("and the bands after it",
		fmt.Sprint(displaylist.DlFillColour(tapeBoth,
			displaylist.DlNext(tapeBoth, 0))), "-16776961")

	// THE TEXT STAGE, which is the fifth of SPEC 2.2.1's five and the last to be
	// wired. A PARAGRAPH IS BROKEN INTO LINES AND MEASURED.
	//
	// AND THE ROWS ASSERT THE LINE COUNT AND NOT THE PAGE COUNT, which is the
	// finding this slice ended on rather than a weaker claim. `bl-layout` reads the
	// lines arena only when it is given a page's ROOM -- the `paralines` path at
	// `blocklayout.kin` -- and `rd-run` hands it `lu-none`, which its own comment
	// calls out: `a round that handed layout a page's room instead is P3.14's leaf,
	// and the loop it needs is the one thing between this and a document that
	// breaks`. So a paragraph's lines are measured correctly and cannot yet change
	// its height. Asserting pages here would have asserted the gap.
	//
	// A REAL FONT AND NOT A SYNTHETIC ONE, which is load-bearing: the rows above
	// serve `oneSfnt`, which has no glyph advances, and a paragraph shaped with it
	// breaks into one line whatever it says. `test/fonts` is vendored for exactly
	// this reason -- its README says bundled rather than resolved, so four targets
	// read one font.
	// AND THE PATH IS RELATIVE TO THE CORPUS AND NOT TO THE REPO: `os.Args[1]` is
	// `test/engine`, which this got wrong and read nothing -- and a font of nought
	// bytes measures nought paragraphs, so every row failed for a reason that had
	// nothing to do with the stage. An unreadable font is a FAIL of its own now
	// rather than a silent zero.
	realFont, fErr := os.ReadFile(filepath.Join(os.Args[1], "..", "fonts",
		"LiberationSansBold.ttf"))
	if fErr != nil || len(realFont) == 0 {
		fmt.Printf("  FAIL the vendored font is unreadable: %v\n", fErr)
		fail++
	}
    // B2: only this temporary inventory is visible; the installed machine is irrelevant.
    {
      fixture,err:=os.MkdirTemp("","nome-engine-system-fonts-");if err!=nil{panic(err)}
      previous,had:=os.LookupEnv("NOME_FONT_PATH")
      func(){defer os.RemoveAll(fixture);defer func(){if had{os.Setenv("NOME_FONT_PATH",previous)}else{os.Unsetenv("NOME_FONT_PATH")}}()
      os.Setenv("NOME_FONT_PATH",fixture)
      font:=append([]byte(nil),realFont...)
      u16:=func(at int)int{return int(font[at])<<8|int(font[at+1])}
      u32:=func(at int)int{return u16(at)<<16|u16(at+2)}
      put16:=func(at,v int){font[at]=byte(v>>8);font[at+1]=byte(v)}
      for t:=0;t<u16(4);t++ {r:=12+t*16;if string(font[r:r+4])=="name" {base:=u32(r+8);store:=base+u16(base+4)
        for j:=0;j<u16(base+2);j++{nr:=base+6+j*12;id:=u16(nr+6);replacement:="";if id==1||id==16{replacement="Arimo"};if id==4{replacement="Nome System Bold"};if id==6{replacement="NomeSystemBold"};if replacement!=""&&u16(nr)==3{encoded:=utf16.Encode([]rune(replacement));if len(encoded)*2<=u16(nr+8){p:=store+u16(nr+10);for k,c:=range encoded{put16(p+2*k,int(c))};put16(nr+8,len(encoded)*2)}}}
      }}
      os.WriteFile(filepath.Join(fixture,"fixture.ttf"),font,0600)
      medium:=nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64}
      document:=func(mode,css string)(*nomeapi.Document,*nomeapi.Engine){c:=nomeapi.NewConfig();c.Setting("font-sources",mode);c.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});c.BaseURL="https://system.test/";g:=nomeapi.New(c);d:=g.Expand(`<style>body{font:16px Arimo}`+css+`</style><p>AV Bold</p>`);d.Resolve(g);return d,g}
      hasFixture:=func(d *nomeapi.Document)bool{for i:=0;i<d.FaceCount();i++{if bytes.Equal(d.FaceBytes(i),font){return true}};return false}
      for _,mode:=range []string{"bundled","bundled+system","system+bundled"}{d,g:=document(mode,"");check("system fonts: opted-in inventory "+mode,fmt.Sprint(hasFixture(d)),fmt.Sprint(mode!="bundled"));_ = g.Emit(g.Project(d,medium),d)}
      // Both sources supply Arimo, with observably different programs.
      d0,g0:=document("bundled","");p0:=g0.Emit(g0.Project(d0,medium),d0)
      d1,g1:=document("bundled+system","");p1:=g1.Emit(g1.Project(d1,medium),d1)
      d2,g2:=document("system+bundled","");p2:=g2.Emit(g2.Project(d2,medium),d2)
      check("system fonts: bundled-first preserves selected PDF",fmt.Sprint(bytes.Equal(p0,p1)),"true")
      check("system fonts: system-first changes selected PDF",fmt.Sprint(bytes.Equal(p0,p2)),"false")
      authorCSS:=`@font-face{font-family:Arimo;src:url(author.ttf)}`
      authorDoc,authorEngine:=document("bundled",authorCSS)
      authorPDF:=authorEngine.Emit(authorEngine.Project(authorDoc,medium),authorDoc)
      for _,mode:=range []string{"bundled+system","system+bundled"}{for _,family:=range []string{"Arial","sans-serif"}{d,g:=document(mode,authorCSS+`body{font-family:`+family+`}`);check("system fonts: authored mapped family "+mode+" "+family,fmt.Sprint(bytes.Equal(g.Emit(g.Project(d,medium),d),authorPDF)),"true")}}
      for _,name:=range []string{"Nome System Bold","NomeSystemBold"}{d,_:=document("bundled+system",`@font-face{font-family:Local;src:local("`+name+`")}body{font-family:Local}`);family,_,_:=d.FaceAt(0);check("system fonts: local full or PostScript "+name,family,"Local")}
      d,_:=document("bundled",`@font-face{font-family:Local;src:local("Nome System Bold"),url(fallback.ttf)}body{font-family:Local}`)
      check("system fonts: bundled skips local and fetches fallback",fmt.Sprint(bytes.Equal(d.FaceBytes(0),realFont)),"true")
      os.Remove(filepath.Join(fixture,"fixture.ttf"))
      d,_=document("system+bundled","");check("system fonts: removal invalidates cached directory index",fmt.Sprint(hasFixture(d)),"false")
      os.WriteFile(filepath.Join(fixture,"renamed.ttf"),font,0600)
      d,_=document("system+bundled","");check("system fonts: addition invalidates cached directory index",fmt.Sprint(hasFixture(d)),"true")
      }()
    }
	// Production table survey: these two fills are the first two cells in
	// the realistic invoice fixture, through the embedder's real projection.
	// Before integration both were 536px wide and stacked vertically (10
	// pages). Column widths now follow 8%/48% of the 535px inner grid;
	// the row is 2*16px + 2*5px padding + two half 1px borders = 43px.
	{
		source, err := os.ReadFile(filepath.Join(os.Args[1], "..", "driver", "render", "table-invoice.html"))
		if err != nil {
			panic(err)
		}
		html := strings.Replace(string(source), "<td>1</td><td>", `<td style="background:#ff0000">1</td><td style="background:#0000ff">`, 1)
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome { return resources.Outcome{Kind: resources.Found, Bytes: realFont} })
		g := nomeapi.New(cfg)
		doc := g.Expand(html)
		doc.Resolve(g)
		pr := g.Project(doc, nomeapi.Medium{Inline: 38400, FirstRoom: 48640, NextRoom: 48640, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})
		var rects []string
		for page := int32(0); page < pr.Pages(); page++ {
			tape := port.NewCells()
			pr.DisplayList(g, doc, page, tape)
			for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
				if displaylist.DlOp(tape, at) != 1 {
					continue
				}
				color := displaylist.DlFillColour(tape, at)
				if color != -65536 && color != -16776961 {
					continue
				}
				pa := displaylist.DlFillPathAt(tape, at)
				x, y := port.CellsAt(tape, pa+2), port.CellsAt(tape, pa+3)
				w, h := port.CellsAt(tape, pa+6)-x, port.CellsAt(tape, pa+7)-y
				rects = append(rects, fmt.Sprintf("%d:%d,%d,%d,%d", page, x, y, w, h))
			}
		}
		check("production tables: invoice first two cells grid geometry", strings.Join(rects, " "), "0:32,7904,2739,2752 0:2771,7904,16436,2752")
		check("production tables: invoice pages", fmt.Sprint(pr.Pages()), "3")
	}
	// `lc` answers the line count of every box that is a paragraph, in box order.
	lc := func(html string) []int32 {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		doc := g.Expand(html)
		doc.Resolve(g)
		facts, model := port.NewCells(), port.NewCells()
		doc.LayoutFacts(g, facts, model)
		lines, heights := port.NewCells(), port.NewCells()
		doc.TextPass(g, facts, model, lines, heights,
			port.NewCells(), port.NewCells(), port.NewCells(), port.NewCells(),
			port.NewCells(), 25600, wm.WmLtr())
		var out []int32
		for b := int32(0); b < doc.BoxCount(g); b++ {
			if n := blocklayout.BlLineCount(lines, b); n > 0 {
				out = append(out, n)
			}
		}
		return out
	}
	// B1: geometry fixtures request their authored face; serif now maps to Tinos.
	const fontCSS = `@font-face{font-family:A;src:url(a.ttf)}html{font-family:A}`


	// D1172: CSS2.1 11.1.1, Overflow3 3/5. LU = px*64.
	// Border box 114x34, padding box (2,2) 110x30; red child 160x40.
	overflowProbe := func(css, body string, room int32) ([]string, []int32) {
		cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/f/"
		cfg.Resolver("https",func(u string) resources.Outcome {
            if strings.HasSuffix(u,".svg") {return resources.Outcome{Kind:resources.Found,Bytes:[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="160" height="40"><rect width="160" height="40" fill="red"/></svg>`)}}
            if strings.HasSuffix(u,".png") {b,e:=os.ReadFile(filepath.Join(os.Args[1],"..","acceptance","assets","logo.png"));if e==nil {return resources.Outcome{Kind:resources.Found,Bytes:b}}}
            return resources.Outcome{Kind:resources.Found,Bytes:realFont}})
		g:=nomeapi.New(cfg);d:=g.Expand(`<style>`+fontCSS+`html,body{margin:0;padding:0}body{font:16px A}div{margin:0}#box{width:100px;height:20px;padding:5px;border:2px solid blue}`+css+`</style>`+body);d.Resolve(g)
		pr:=g.Project(d,nomeapi.Medium{Inline:25600,FirstRoom:room,NextRoom:room,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()})
		var scopes []string;var glyphs []int32
		for pg:=int32(0);pg<pr.Pages();pg++ {t:=port.NewCells();pr.DisplayList(g,d,pg,t);var clips []string
			for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {op:=displaylist.DlOp(t,a)
				if op==displaylist.DlClipPush() {pa:=displaylist.DlClipPathAt(t,a);n:=port.CellsAt(t,pa+1);loX,loY,hiX,hiY:=int32(134217727),int32(134217727),int32(-134217728),int32(-134217728)
					for j:=int32(0);j<n;j++ {x,y:=port.CellsAt(t,pa+2+j*2),port.CellsAt(t,pa+3+j*2);if x<loX {loX=x};if y<loY {loY=y};if x>hiX {hiX=x};if y>hiY {hiY=y}}
					shape:="rect";if n>4 {shape="round"};clips=append(clips,fmt.Sprintf("%s:%d,%d,%d,%d",shape,loX,loY,hiX-loX,hiY-loY))
				};if op==displaylist.DlClipPop() {clips=clips[:len(clips)-1]}
				if (op==displaylist.DlFill() && displaylist.DlFillColour(t,a)==-65536) || op==displaylist.DlImage() {scopes=append(scopes,fmt.Sprintf("%d:%v",pg,clips))}
				if op==displaylist.DlGlyphs() || op==29 {for j:=int32(0);j<displaylist.DlGlyphCount(t,a);j++ {glyphs=append(glyphs,displaylist.DlGlyphId(t,a,j))}}
			};if len(clips)!=0 {panic("unbalanced overflow clips")}
		};return scopes,glyphs
	}
	const overChild=`<div id=box><div style="width:160px;height:40px;background:red"></div></div>`
	for _,v:=range []string{"hidden","clip","scroll","auto"} {s,_:=overflowProbe(`#box{overflow:`+v+`}`,overChild,19200);check("HTML overflow: "+v+" clips descendant padding box",fmt.Sprint(s),"[0:[rect:128,128,7040,1920]]")}
	{
		s,_:=overflowProbe(`#box{overflow:visible}`,overChild,19200);check("HTML overflow: visible control",fmt.Sprint(s),"[0:[]]")
		s,_=overflowProbe(`#box{overflow:hidden;border-radius:12px}`,overChild,19200);check("HTML overflow: rounded padding edge",fmt.Sprint(s),"[0:[rect:128,128,7040,1920 round:128,128,7040,1920]]")
		s,_=overflowProbe(`#box{overflow:clip;border-radius:50%}`,overChild,19200);check("HTML overflow: percentage rounded edge",fmt.Sprint(s),"[0:[rect:128,128,7040,1920 round:128,128,7040,1920]]")
		s,_=overflowProbe(`#box{overflow-x:clip;overflow-y:visible}`,overChild,19200);check("HTML overflow: clip only x",fmt.Sprint(s),"[0:[rect:128,-134217728,7040,268435455]]")
		s,_=overflowProbe(`#box{overflow-x:visible;overflow-y:clip}`,overChild,19200);check("HTML overflow: clip only y",fmt.Sprint(s),"[0:[rect:-134217728,128,268435455,1920]]")
		s,_=overflowProbe(`#box{overflow-x:hidden;overflow-y:visible}`,overChild,19200);check("HTML overflow: visible computes to auto beside hidden",fmt.Sprint(s),"[0:[rect:128,128,7040,1920]]")
		s,_=overflowProbe(`#box{overflow-x:clip;overflow-y:auto}`,overChild,19200);check("HTML overflow: clip computes to hidden beside auto",fmt.Sprint(s),"[0:[rect:128,128,7040,1920]]")
	}
	for _,tc:=range []struct{name,css,body,want string}{
		{"absolute containing block",`#box{position:relative;overflow:hidden}`,`<div id=box><div style="position:absolute;left:120px;width:20px;height:20px;background:red"></div></div>`,"[0:[rect:128,128,7040,1920]]"},
		{"absolute bypasses intervening overflow",`#box{overflow:hidden}`,`<div style="position:relative"><div id=box><div style="position:absolute;left:120px;width:20px;height:20px;background:red"></div></div></div>`,"[0:[]]"},
		{"absolute descendants inherit bypass",`#box{overflow:hidden}`,`<div style="position:relative"><div id=box><div style="position:absolute;left:120px"><div style="width:20px;height:20px;background:red"></div></div></div></div>`,"[0:[]]"},
		{"fixed escapes ancestors",`#box{position:relative;overflow:hidden}`,`<div id=box><div style="position:fixed;left:120px;width:20px;height:20px;background:red"></div></div>`,"[0:[]]"},
		{"relative child stays clipped",`#box{overflow:hidden}`,`<div id=box><div style="position:relative;left:120px;width:20px;height:20px;background:red"></div></div>`,"[0:[rect:128,128,7040,1920]]"},
		{"own background stays outside own clip",`#box{overflow:hidden;background:red}`,`<div id=box></div>`,"[0:[]]"},
		{"nested clips intersect",`#box{overflow:hidden}`,`<div id=box><div style="width:80px;height:15px;overflow:clip"><div style="width:160px;height:40px;background:red"></div></div></div>`,"[0:[rect:448,448,5120,960 rect:128,128,7040,1920]]"},
	} {s,_:=overflowProbe(tc.css,tc.body,19200);check("HTML overflow: "+tc.name,fmt.Sprint(s),tc.want)}

	{
		s,_:=overflowProbe(`#box{height:auto;overflow:hidden}`,`<div id=box><div style="width:160px;height:80px;background:red"></div><div style="width:160px;height:80px;background:red"></div></div>`,6400)
		// D1216: the second 80px child (a definite size) now breaks at the
		// page's end (css-break-3 5.3) instead of moving whole, so page one
		// clips two children to the box's 98px there and page two the rest.
		check("HTML overflow: slice clips page one and resumed page",fmt.Sprint(s),"[0:[rect:128,128,7040,6272] 0:[rect:128,128,7040,6272] 1:[rect:128,0,7040,4608]]")
		s,_=overflowProbe(`#box{height:auto;overflow:hidden;box-decoration-break:clone}`,`<div id=box><div style="width:160px;height:80px;background:red"></div><div style="width:160px;height:80px;background:red"></div></div>`,6400)
		check("HTML overflow: clone repeats padding clip on both pages",fmt.Sprint(s),"[0:[rect:128,128,7040,6144] 0:[rect:128,128,7040,6144] 1:[rect:128,128,7040,5376]]")
		s,_=overflowProbe(`body{overflow:hidden}`,`<div style="width:160px;height:40px;background:red"></div>`,19200)
		check("HTML overflow: body overflow propagates to page viewport",fmt.Sprint(s),"[0:[]]")
		s,_=overflowProbe(`span{overflow:hidden}`,`<p style="margin:0"><span><span style="display:inline-block;width:160px;height:40px;background:red"></span></span></p>`,19200)
		check("HTML overflow: ordinary inline overflow does not apply",fmt.Sprint(s),"[0:[]]")
	}

	for _,kind:=range []string{"svg","png"} {s,_:=overflowProbe(`#box{overflow:hidden}`,`<div id=box><img src="image.`+kind+`" style="width:160px;height:40px"></div>`,19200);check("HTML overflow: clips "+kind+" replaced content",fmt.Sprint(s),"[0:[rect:128,128,7040,1920]]")}
	{
		s,_:=overflowProbe(`#box{overflow:hidden}`,overChild+`<div style="width:160px;height:20px;background:red"></div>`,19200)
		check("HTML overflow: sibling has no inherited clip",fmt.Sprint(s),"[0:[rect:128,128,7040,1920] 0:[]]")
		s,_=overflowProbe(`#box{height:auto;overflow:hidden;border-radius:12px}`,`<div id=box><div style="width:160px;height:80px;background:red"></div><div style="width:160px;height:80px;background:red"></div></div>`,6400)
		check("HTML overflow: rounded slice uses one joined outline across pages",fmt.Sprint(s),"[0:[rect:128,128,7040,6272 round:128,128,7040,10880] 0:[rect:128,128,7040,6272 round:128,128,7040,10880] 1:[rect:128,0,7040,4608 round:128,-6272,7040,10880]]")
	}
	{
		// CD22, Overflow3 3 and 5.1: the overflow clip edge is the padding
		// edge (#box: border 2px=128LU, padding box 110x30=7040x1920), and
		// text-overflow:clip cuts nothing nearer. Only an ellipsis line keeps
		// its line-edge cut (content x 7px=448LU, 100px=6400LU). Each
		// distinct clip stack around the glyph runs, once.
		glyphClips:=func(css,body string) string {
			cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/f/"
			cfg.Resolver("https",func(u string) resources.Outcome {return resources.Outcome{Kind:resources.Found,Bytes:realFont}})
			g:=nomeapi.New(cfg);d:=g.Expand(`<style>`+fontCSS+`html,body{margin:0;padding:0}body{font:16px A}div{margin:0}#box{width:100px;height:20px;padding:5px;border:2px solid blue}`+css+`</style>`+body);d.Resolve(g)
			pr:=g.Project(d,nomeapi.Medium{Inline:25600,FirstRoom:19200,NextRoom:19200,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()})
			var out []string
			for pg:=int32(0);pg<pr.Pages();pg++ {t:=port.NewCells();pr.DisplayList(g,d,pg,t);var clips []string
				for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a) {op:=displaylist.DlOp(t,a)
					if op==displaylist.DlClipPush() {pa:=displaylist.DlClipPathAt(t,a);n:=port.CellsAt(t,pa+1);loX,loY,hiX,hiY:=int32(134217727),int32(134217727),int32(-134217728),int32(-134217728)
						for j:=int32(0);j<n;j++ {x,y:=port.CellsAt(t,pa+2+j*2),port.CellsAt(t,pa+3+j*2);if x<loX {loX=x};if y<loY {loY=y};if x>hiX {hiX=x};if y>hiY {hiY=y}}
						clips=append(clips,fmt.Sprintf("%d,%d,%d,%d",loX,loY,hiX-loX,hiY-loY))}
					if op==displaylist.DlClipPop() {clips=clips[:len(clips)-1]}
					if op==displaylist.DlGlyphs() || op==29 {c:=fmt.Sprint(clips);seen:=false;for _,o:=range out {if o==c {seen=true}};if !seen {out=append(out,c)}}}}
			return strings.Join(out," ")
		}
		check("HTML overflow text: one clipped line is clipped at the padding edge",glyphClips(`#box{overflow:hidden;white-space:nowrap}`,`<div id=box>AAAAAAAAAAAA</div>`),"[128,128,7040,1920]")
		check("HTML overflow text: text-overflow clip on overflow auto cuts at the padding edge too",glyphClips(`#box{overflow:auto;white-space:nowrap;text-overflow:clip}`,`<div id=box>AAAAAAAAAAAA</div>`),"[128,128,7040,1920]")
		check("HTML overflow text: two lines were already clipped at the padding edge",glyphClips(`#box{overflow:hidden;white-space:pre}`,"<div id=box>AAAAAAAAAAAA\nAAAAAAAAAAAA</div>"),"[128,128,7040,1920]")
		check("HTML overflow text: a select's value keeps its content-area cut",fmt.Sprint(len(strings.Fields(glyphClips(``,`<select style="width:60px"><option>AAAA</option></select>`)))),"2")
		check("HTML overflow text: an ellipsis line keeps its line-edge cut",glyphClips(`#box{overflow:hidden;white-space:nowrap;text-overflow:ellipsis}`,`<div id=box>AAAAAAAAAAAA</div>`),"[128,128,7040,1920 448,-134217728,6400,268435455]")
	}
	for _,tc:=range []struct{name,css,text string;n int}{
		{"ellipsis","overflow:hidden;text-overflow:ellipsis","AAAA",3},
		{"clip","overflow:hidden;text-overflow:clip","AAAA",4},
		{"fits","overflow:hidden;text-overflow:ellipsis","AA",2},
		{"visible ignores ellipsis","overflow:visible;text-overflow:ellipsis","AAAA",4},
		{"clip keyword ellipsis","overflow:clip;text-overflow:ellipsis","AAAA",3},
		{"scroll ellipsis","overflow:scroll;text-overflow:ellipsis","AAAA",3},
		{"auto ellipsis","overflow:auto;text-overflow:ellipsis","AAAA",3},
	} {_,ids:=overflowProbe(`p{margin:0;width:40px;white-space:nowrap;`+tc.css+`}`,`<p>`+tc.text+`</p>`,19200);check("HTML overflow text: "+tc.name+" glyph count",fmt.Sprint(len(ids)),fmt.Sprint(tc.n))
		if tc.n==3 {check("HTML overflow text: "+tc.name+" marker glyph",fmt.Sprint(ids[len(ids)-1]),fmt.Sprint(cmap.GlyphFor(realFont,8230)))}
	}

	for _,tc:=range []struct{name,css,text string;n int}{
		{"nested inline owners","",`<span>AA</span><span>AA</span>`,3},
		{"feature metadata","font-feature-settings:'kern' off",`AAAA`,3},
		{"combining grapheme","",`A&#x301;AAA`,3},
		{"RTL visual end","direction:rtl",`AAAA`,3},
		{"narrow first character","width:5px",`AAAA`,2},
	} {_,ids:=overflowProbe(`p{margin:0;width:40px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;`+tc.css+`}`,`<p>`+tc.text+`</p>`,19200);check("HTML overflow text: "+tc.name,fmt.Sprint(len(ids)),fmt.Sprint(tc.n))}

	{
		s,_:=overflowProbe(`p{margin:0;width:40px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}`,`<p>AA<span style="display:inline-block;width:30px;height:20px;background:red"><b>Hi</b></span>AA</p>`,19200)
		check("HTML overflow text: elided atomic hides its complete painted subtree",fmt.Sprint(s),"[]")
		s,_=overflowProbe(`p{margin:0;width:40px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}`,`<p><span style="display:inline-block;width:50px;height:20px;background:red"></span>AA</p>`,19200)
		check("HTML overflow text: first atomic is clipped rather than elided",fmt.Sprint(len(s)),"1")
	}

	{
		s,_:=overflowProbe(`#box{overflow:hidden}`,`<div id=box><div style="width:160px;height:80px;background:red"></div><div style="width:160px;height:80px;background:red"></div></div>`,6400)
		check("HTML overflow: fixed-height overflow stays on the clipped owner page",fmt.Sprint(s),"[0:[rect:128,128,7040,1920] 0:[rect:128,128,7040,1920]]")
		_,ids:=overflowProbe(`p{margin:0;width:40px;height:200px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}`,`<p>AAAA</p>`,6400)
		check("HTML overflow text: single marker in a tall declared box",fmt.Sprint(len(ids)),"3")
	}
	// D1170: CSS Text3 §§3,4.1,5.1,5.2,5.4. At 16px, A=11.5546875px,
	// space=4.4453125px (bundled hmtx). Two As fit 24px, three do not.
	for _, tc := range []struct{name, css, text, want string}{
		{"normal", "width:30px", "AA AA", "[2]"},
		{"nowrap", "width:30px;white-space:nowrap", "AA AA", "[1]"},
		{"pre", "width:30px;white-space:pre", "AA AA\nAA AA", "[2]"},
		{"pre-wrap", "width:20px;white-space:pre-wrap", "A    B", "[2]"},
		{"pre-line", "width:30px;white-space:pre-line", "AA   AA\n AA", "[3]"},
		{"break-spaces", "width:20px;white-space:break-spaces", "A    B", "[3]"},
		{"break-all", "width:24px;word-break:break-all", "AAAA", "[2]"},
		{"anywhere", "width:24px;overflow-wrap:anywhere", "AAAA", "[2]"},
		{"break-word", "width:24px;overflow-wrap:break-word", "AAAA", "[2]"},
		{"word-break alias", "width:24px;word-break:break-word;overflow-wrap:normal", "AAAA", "[2]"},
		{"line-break anywhere", "width:24px;line-break:anywhere", "AAAA", "[2]"},
		{"nowrap beats emergency", "width:24px;white-space:nowrap;overflow-wrap:anywhere;word-break:break-all", "AAAA AA", "[1]"},
		{"pre beats emergency", "width:24px;white-space:pre;overflow-wrap:break-word", "AAAA\nAAAA", "[2]"},
		{"inline nowrap", "width:30px", `<span style="white-space:nowrap">AA AA</span> AA`, "[2]"},
		{"inline break-all", "width:24px", `<span style="word-break:break-all">AAAA</span>`, "[2]"},
		{"none keeps tailoring", "width:24px;word-break:break-all;hyphens:none", "AAAA", "[2]"},
        {"nowrap rejects auto hyphens", "width:32px;white-space:nowrap;hyphens:auto", "hyphenation", "[1]"},
		{"auto keeps tailoring", "width:24px;overflow-wrap:anywhere;hyphens:auto", "AAAA", "[2]"},
        {"longhands break-spaces nowrap", "width:24px;white-space-collapse:break-spaces;text-wrap-mode:nowrap", "AAAA AA", "[1]"},
        {"longhands preserve-breaks nowrap", "width:24px;white-space-collapse:preserve-breaks;text-wrap-mode:nowrap", "AA AA\nAA AA", "[2]"},
		{"entity CR pre", "width:30px;white-space:pre", "AA&#13;AA", "[1]"},
		{"grapheme emergency", "width:12px;overflow-wrap:anywhere", "A\u0301A\u0301", "[2]"},
	} {
		check("CSS break controls: "+tc.name,fmt.Sprint(lc(`<html lang=en><style>`+fontCSS+`body{margin:0}p{font:16px A;line-height:20px;margin:0;`+tc.css+`}</style><p>`+tc.text+`</p>`)),tc.want)
	}

	controlWidths := func(css, text string) string {
		cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/f/"
		cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}})
		eng:=nomeapi.New(cfg);d:=eng.Expand(`<style>`+fontCSS+`body{margin:0}p{font:16px A;line-height:20px;`+css+`}</style><p>`+text+`</p>`);d.Resolve(eng)
		facts,model,lines,intr:=port.NewCells(),port.NewCells(),port.NewCells(),port.NewCells();d.LayoutFacts(eng,facts,model)
		d.TextPass(eng,facts,model,lines,port.NewCells(),port.NewCells(),port.NewCells(),port.NewCells(),port.NewCells(),intr,25600,wm.WmLtr())
		for b:=int32(0);b<d.BoxCount(eng);b++ {if blocklayout.BlLineCount(lines,b)>0{return fmt.Sprintf("%d:%d",port.CellsAt(intr,b*blocklayout.BlInStride()+blocklayout.BlInMin()),port.CellsAt(intr,b*blocklayout.BlInStride()+blocklayout.BlInMax()))}}
		return "missing"
	}
	// Intrinsic measures round each advance to LayoutUnits: A=round(1479/2)=740,
	// A before space=round(1403/2)=702, space=round(569/2)=285; the
	// space before A is round(493/2)=247. hb-shape independently confirms GPOS.
	// Emergency opportunities change the minimum, never the maximum.
	for _, tc:=range []struct{css,text,want string}{
		{"", "AAAA", "2960:2960"},
		{"overflow-wrap:anywhere", "AAAA", "740:2960"},
		{"overflow-wrap:break-word", "AAAA", "2960:2960"},
		{"word-break:break-word;overflow-wrap:normal", "AAAA", "740:2960"},
		{"word-break:break-all", "AAAA", "740:2960"},
		{"white-space:nowrap", "AA AA", "3169:3169"},
		{"white-space:pre", "A ", "987:987"},
		{"white-space:pre-wrap", "A ", "702:987"},
		{"white-space:break-spaces", "A ", "987:987"},
        {"", "A\u2002", "740:740"},
        {"white-space:pre", "A\u2002", "1252:1252"},
        {"white-space:pre-wrap", "A\u2002", "740:1252"},
        {"white-space:break-spaces", "A\u2002", "1252:1252"},
	} { check("CSS break intrinsic: "+tc.css+" / "+tc.text,controlWidths(tc.css,tc.text),tc.want) }

	{
		cjkFont,err:=os.ReadFile(filepath.Join(os.Args[1],"..","fonts","TextControls.ttf"));if err!=nil{panic(err)}
		savedFont:=realFont;realFont=cjkFont
		for _,tc:=range []struct{name,css,text,want string}{
			{"normal", "word-break:normal", "日本", "[2]"},
			{"keep-all", "word-break:keep-all", "日本", "[1]"},
			{"loose", "line-break:loose", "日ぁ", "[2]"},
			{"normal kana", "line-break:normal", "日ぁ", "[1]"},
			{"strict", "line-break:strict", "日ぁ", "[1]"},
            {"nowrap children boundary", "", `<span style="white-space:nowrap">日</span><span style="white-space:nowrap">本</span>`, "[2]"},
            {"nested nowrap ancestor boundary", "", `<span style="white-space:nowrap"><span style="white-space:normal">日</span><span style="white-space:normal">本</span></span>`, "[1]"},
            {"nowrap parent boundary", "white-space:nowrap", `<span style="white-space:normal">日</span><span style="white-space:normal">本</span>`, "[1]"},
            {"space owns opportunity", "white-space:nowrap", `<span style="white-space:normal">日 </span>本`, "[2]"},
		} {check("CSS break CJK: "+tc.name,fmt.Sprint(lc(`<html lang=ja><style>`+fontCSS+`body{margin:0}p{font:16px A;line-height:20px;width:12px;margin:0;`+tc.css+`}</style><p>`+tc.text+`</p>`)),tc.want)}
		realFont=savedFont
	}

    { // CSS2.2 16.4 permits negative tracking. AA is still one unbroken word.
      negativeSpacing:=func()(got string){defer func(){if recover()!=nil{got="panic"}}();return fmt.Sprint(lc(`<style>`+fontCSS+`body{margin:0}p{font:16px A;margin:0;letter-spacing:-9152.203125px}</style><p>AA</p>`))}
      check("CSS break metadata: negative advances remain widths",negativeSpacing(),"[1]")
    }

	// GCPM 3 2.2,2.4.1: a 20px note's bottom is at the 100px page
	// area's foot, so y=(100-20)*64=5120, width=200*64=12800.
	// These are hand-derived area/flow geometries; Chrome's float fallback
	// cannot supply expectations for the production input.
	footGeometry := func(css, body string, first, next int32) map[string]string {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome {
            if strings.HasSuffix(u,"/note.png") {b,err:=os.ReadFile(filepath.Join(os.Args[1],"..","acceptance","assets","logo.png"));if err!=nil {panic(err)};return resources.Outcome{Kind:resources.Found,Bytes:b}}
            return resources.Outcome{Kind: resources.Found, Bytes: realFont}
        })
		g := nomeapi.New(cfg)
		d := g.Expand(`<style>`+fontCSS+`html{font:10px A;line-height:20px}body,p,div{margin:0}.note{float:footnote;font:10px A;line-height:10px;background:blue;height:20px}.tail{height:20px;background:red}.note::footnote-call{content:counter(footnote);vertical-align:baseline}.note::footnote-marker{content:counter(footnote) ". "}`+css+`</style>`+body)
		d.Resolve(g)

		pr := g.Project(d, nomeapi.Medium{Inline:12800, FirstRoom:first, NextRoom:next, Mode:wm.WmHorizontalTb(), Dir:wm.WmLtr()})
		fills := map[int32][]string{}
		digits := map[int32]int{}
		imageCount:=0
		var blueWidths []string
		var boxWidths []string
        var areaWidths,areaHeights []string
		var onePages []string
		var threePages []string
		var paintOrder []string
        var areaAlphas []string
		var noteGlyphs [][4]int32
		nLineYs:=map[int32]map[int32]bool{}
		for page:=int32(0);page<pr.Pages();page++ {
            boxWidths=append(boxWidths,fmt.Sprint(pr.BoxWidth(page)))
            areaWidths=append(areaWidths,fmt.Sprint(pr.PageWidth(page)));areaHeights=append(areaHeights,fmt.Sprint(pr.PageHeight(page)))
			tape:=port.NewCells();pr.DisplayList(g,d,page,tape)
            alphas:=[]int32{255}
			for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at) {
				if displaylist.DlOp(tape,at)==displaylist.DlGroup() {alphas=append(alphas,alphas[len(alphas)-1]*displaylist.DlGroupAlpha(tape,at)/255)}
                if displaylist.DlOp(tape,at)==displaylist.DlUngroup() {alphas=alphas[:len(alphas)-1]}
                if displaylist.DlOp(tape,at)==displaylist.DlImage() {imageCount++}
				if displaylist.DlOp(tape,at)==displaylist.DlFill() {
					pa:=displaylist.DlFillPathAt(tape,at);x:=port.CellsAt(tape,pa+2);y:=port.CellsAt(tape,pa+3)
					col:=displaylist.DlFillColour(tape,at)
					if col==-16776961 {blueWidths=append(blueWidths,fmt.Sprint(port.CellsAt(tape,pa+6)-x))}
					if col == -16711936 {areaAlphas=append(areaAlphas,fmt.Sprint(alphas[len(alphas)-1]))}
                    if col == -1 {paintOrder=append(paintOrder,"canvas")}; if col == -16711936 {paintOrder=append(paintOrder,"area")}; if col == -16776961 {paintOrder=append(paintOrder,"note")}
					fills[col]=append(fills[col],fmt.Sprintf("%d:%d,%d,%d,%d",page,x,y,port.CellsAt(tape,pa+6)-x,port.CellsAt(tape,pa+7)-y))
				}
				if displaylist.DlOp(tape,at)==displaylist.DlGlyphs() {
					for k:=int32(0);k<displaylist.DlGlyphCount(tape,at);k++ { gid:=displaylist.DlGlyphId(tape,at,k); digits[gid]++; if gid==49 {if nLineYs[page]==nil {nLineYs[page]=map[int32]bool{}};nLineYs[page][displaylist.DlGlyphY(tape,at,k)]=true}; if gid==49 || gid==48 {noteGlyphs=append(noteGlyphs,[4]int32{page,displaylist.DlGlyphX(tape,at,k),displaylist.DlGlyphY(tape,at,k),gid})}; if displaylist.DlGlyphId(tape,at,k)==22 {threePages=append(threePages,fmt.Sprint(page))}; if displaylist.DlGlyphId(tape,at,k)==20 {onePages=append(onePages,fmt.Sprint(page))} }
				}
			}
		}
		linkCount:=0; uri:=false; gotoPage:=-1; if strings.Contains(body,"href=") {pdf:=string(g.Emit(pr,d));linkCount=strings.Count(pdf,"/Subtype /Link");uri=strings.Contains(pdf,"/URI (https://example.org/f/source)");dest:=regexp.MustCompile(`/Dest \[([0-9]+) 0 R /XYZ`).FindStringSubmatch(pdf);pageObjs:=regexp.MustCompile(`([0-9]+) 0 obj\s*<</Type /Page `).FindAllStringSubmatch(pdf,-1);if dest!=nil {for k,p:=range pageObjs {if p[1]==dest[1] {gotoPage=k}}}}
		var nLines []string; for pg:=int32(0);pg<pr.Pages();pg++ {if len(nLineYs[pg])>0 {nLines=append(nLines,fmt.Sprintf("%d:%d",pg,len(nLineYs[pg])))}}
		var nMinXs,nMinYs,nMaxRs []string
        for pg:=int32(0);pg<pr.Pages();pg++ {mx,my,mr:=int32(1<<30),int32(1<<30),int32(-1);for _,g:=range noteGlyphs {if g[0]==pg&&g[3]==49 {if g[1]<mx {mx=g[1]};if g[2]<my {my=g[2]};if g[1]+462>mr {mr=g[1]+462}}};if mr>=0 {nMinXs=append(nMinXs,fmt.Sprintf("%d:%d",pg,mx));nMinYs=append(nMinYs,fmt.Sprintf("%d:%d",pg,my));nMaxRs=append(nMaxRs,fmt.Sprintf("%d:%d",pg,mr))}}
        shared:=len(noteGlyphs)>=2 && noteGlyphs[0][0]==noteGlyphs[1][0] && noteGlyphs[0][2]==noteGlyphs[1][2] && noteGlyphs[0][1]<noteGlyphs[1][1]
		return map[string]string{"area-alphas":strings.Join(areaAlphas," "),"n-min-xs":strings.Join(nMinXs," "),"n-min-ys":strings.Join(nMinYs," "),"n-max-rs":strings.Join(nMaxRs," "),"area-widths":strings.Join(areaWidths," "),"area-heights":strings.Join(areaHeights," "),"box-widths":strings.Join(boxWidths," "),"blue-widths":strings.Join(blueWidths," "),"goto-page":fmt.Sprint(gotoPage),"link-count":fmt.Sprint(linkCount),"source-uri":fmt.Sprint(uri),"images":fmt.Sprint(imageCount),"n-lines":strings.Join(nLines," "),"inline-shared":fmt.Sprint(shared),"n-count":fmt.Sprint(digits[49]),"m-count":fmt.Sprint(digits[48]),"paint-order":strings.Join(paintOrder," "),"pages":fmt.Sprint(pr.Pages()),"area":strings.Join(fills[-16711936]," "),"separator-count":fmt.Sprint(len(fills[-16777216])),"one-pages":strings.Join(onePages," "),"three-pages":strings.Join(threePages," "),"notes":strings.Join(fills[-16776961]," "),"tail":strings.Join(fills[-65536]," "),"ones":fmt.Sprint(digits[20]),"twos":fmt.Sprint(digits[21]),"fives":fmt.Sprint(digits[24]),"sevens":fmt.Sprint(digits[26])}
	}
	footBasic := footGeometry(``, `<p>A<span class=note>N</span>B</p><div class=tail></div>`,6400,6400)
	check("production footnotes: body at page-area foot",footBasic["notes"],"0:0,5120,12800,1280")
	check("production footnotes: body removed from ordinary line flow",footBasic["tail"],"0:0,1280,12800,1280")
	check("production footnotes: real matching call and marker",footBasic["ones"],"2")
	footTwo := footGeometry(``, `<p>A<span class=note>N</span></p><p>B<span class=note>M</span></p><div class=tail></div>`,6400,6400)
	check("production footnotes: document-order area stack",footTwo["notes"],"0:0,3840,12800,1280 0:0,5120,12800,1280")
	check("production footnotes: stable second call and marker",footTwo["twos"],"2")
	footReserve := footGeometry(``, `<p>A<span class=note>N</span></p><p>B</p><p>C</p><p>D</p><div class=tail></div>`,6400,6400)
	check("production footnotes: area reservation moves following content",footReserve["tail"],"1:0,0,12800,1280")
	footFirst := footGeometry(``, `<p>A<span class=note>N</span></p><div class=tail></div>`,2560,6400)
	check("production footnotes: first-page area has its own foot",footFirst["notes"],"0:0,1280,12800,1280")
	check("production footnotes: first-page reservation moves following content",footFirst["tail"],"1:0,0,12800,1280")
	footDeferred := footGeometry(`.note{height:30px}`, `<p>A<span class=note>N</span></p><p>B<span class=note>M</span></p>`,6400,6400)
	check("production footnotes: area limit defers a body to a note-only final page",footDeferred["notes"],"0:0,4480,12800,1920 1:0,4480,12800,1920")
	check("production footnotes: deferred number stays with its call",footDeferred["twos"],"2")
	footSameLine := footGeometry(``, `<p>A<span class=note>N</span>B<span class=note>M</span>C</p>`,6400,6400)
	check("production footnotes: multiple calls on one shaped line",footSameLine["notes"],"0:0,3840,12800,1280 0:0,5120,12800,1280")
	footForced := footGeometry(`.later{break-before:page}`, `<p>A<span class=note>N</span></p><p class=later>B<span class=note>M</span></p>`,6400,6400)
	check("production footnotes: forced break keeps each area's own bodies",footForced["notes"],"0:0,5120,12800,1280 1:0,5120,12800,1280")
	footLong := footGeometry(`.note{height:auto;orphans:1;widows:1}`, `<p>A<span class=note>a<br>b<br>c<br>d<br>e<br>f<br>g<br>h<br>i<br>j<br>k<br>l</span></p>`,6400,6400)
	check("production footnotes: oversized body continues on a note-only page",footLong["notes"],"0:0,3200,12800,3200 1:0,1920,12800,4480")
	check("production footnotes: continuation does not repeat the marker",footLong["ones"],"2")
	footReset := footGeometry(`html{counter-reset:footnote 3}.note{counter-increment:footnote 2}`, `<p>A<span class=note>N</span></p><p>B<span class=note>M</span></p>`,6400,6400)
	check("production footnotes: authored counter reset and increment",footReset["fives"]+" "+footReset["sevens"],"2 2")
	footAbsent := footGeometry(`.c::before{counter-increment:footnote;content:counter(footnote)}`, `<p><span class=c>A</span></p><p><span class=c>B</span></p>`,6400,6400)
	check("production footnotes: ordinary counter scopes unchanged without footnotes",footAbsent["ones"]+" "+footAbsent["twos"],"2 0")
	// GCPM 3 2.8 / Break 3: 30px lead + three 20px lines + 40px
	// note cannot share a page. Line leaves one legal line, block none.
	policyBody := `<div style="height:30px"></div><p>a<br>b<span class=note>N</span><br>c</p><div class=tail></div>`
	footAutoPolicy := footGeometry(`.note{height:40px}`,policyBody,6400,6400)
	check("production footnote policy: auto may leave the call on the previous page",footAutoPolicy["one-pages"],"0 1")
	footLinePolicy := footGeometry(`.note{height:40px;footnote-policy:line}p{orphans:1;widows:1}`,policyBody,6400,6400)
	check("production footnote policy: line moves the call with the body",footLinePolicy["one-pages"],"1 1")
	check("production footnote policy: line keeps one line on the first page",footLinePolicy["tail"],"1:0,2560,12800,1280")
	footBlockPolicy := footGeometry(`.note{height:40px;footnote-policy:block}p{orphans:1;widows:1}`,policyBody,6400,6400)
	check("production footnote policy: block moves the complete paragraph",footBlockPolicy["tail"],"2:0,0,12800,1280")
	footOrphanPolicy := footGeometry(`.note{height:40px;footnote-policy:line}p{orphans:2;widows:1}`,policyBody,6400,6400)
	check("production footnote policy: line honors orphans by moving the paragraph",footOrphanPolicy["tail"],"2:0,0,12800,1280")
	footWidowPolicy := footGeometry(`.note{height:40px;footnote-policy:line}p{orphans:1;widows:3}`,policyBody,6400,6400)
	check("production footnote policy: line honors widows by moving the paragraph",footWidowPolicy["tail"],"2:0,0,12800,1280")
	footRetryPolicy := footGeometry(`.note{height:40px;footnote-policy:line}p{orphans:2;widows:1}`,`<div style="height:30px"></div><p>a<span class=note>N</span><br>b<br>c</p><div class=tail></div>`,6400,6400)
	check("production footnote policy: orphan retry cannot bring the unreserved call back",footRetryPolicy["one-pages"]+";"+footRetryPolicy["tail"],"1 1;2:0,0,12800,1280")
	footFitsPolicy := footGeometry(`.note{footnote-policy:block}`,`<p>a<span class=note>N</span></p><div class=tail></div>`,6400,6400)
	check("production footnote policy: a fitting note forces no break",footFitsPolicy["tail"],"0:0,1280,12800,1280")
	// GCPM3 2.4 / CSS2.1 box arithmetic: the footnote area's margin
	// box ends at y=100. Its own edges are charged once, outside body costs.
	areaTwoBody := `<p>a<span class=note>N</span></p><p>b<span class=note>M</span></p>`
	areaTall := footGeometry(`@page{@footnote{max-height:80px}}.note{height:30px}`,areaTwoBody,6400,6400)
	check("production footnote area: authored cap allows a taller body prefix",areaTall["notes"],"0:0,2560,12800,1920 0:0,4480,12800,1920")
	areaPercent := footGeometry(`@page{@footnote{max-height:25%}}`,areaTwoBody,6400,6400)
	check("production footnote area: percentage cap uses the definite page area",areaPercent["notes"],"0:0,5120,12800,1280 1:0,5120,12800,1280")
	areaNone := footGeometry(`@page{@footnote{max-height:none}}.note{height:30px}`,areaTwoBody,6400,6400)
	check("production footnote area: authored none overrides the UA half-page cap",areaNone["notes"],"0:0,2560,12800,1920 0:0,4480,12800,1920")
	areaEdges := footGeometry(`@page{@footnote{border-top:2px solid black;padding-top:3px;padding-bottom:5px;margin-top:7px;background:lime}}`,`<p>a<span class=note>N</span></p><p>b</p><p>c</p><div class=tail></div>`,6400,6400)
	check("production footnote area: margin border and padding position the body",areaEdges["notes"],"0:0,4800,12800,1280")
	check("production footnote area: background covers its own border box",areaEdges["area"],"0:0,4480,12800,1920")
	check("production footnote area: decoration precedes the note content",areaEdges["paint-order"],"area note")
	check("production footnote area: separator paints through the ordinary border path",fmt.Sprint(areaEdges["separator-count"]!="0"),"true")
	// D1216: the 20px tail now fills the 3px left above the area (css-break-3
	// 5.3) and carries its 17px to page two, instead of moving whole.
	check("production footnote area: all area edges reserve main-flow room once",areaEdges["tail"],"0:0,3840,12800,192 1:0,0,12800,1088")
	areaLong := footGeometry(`@page{@footnote{max-height:20px}}.note{height:auto;orphans:1;widows:1}`,`<p>a<span class=note>a<br>b<br>c<br>d<br>e<br>f<br>g<br>h<br>i<br>j<br>k<br>l</span></p>`,6400,6400)
	check("production footnote area: note-only continuation ignores the authored cap",areaLong["notes"],"0:0,5120,12800,1280 1:0,0,12800,6400")
	areaContentBox := footGeometry(`@page{@footnote{max-height:40px;border-top:2px solid black;padding-top:3px;padding-bottom:5px}}`,areaTwoBody,6400,6400)
	check("production footnote area: content-box cap excludes the area edges",areaContentBox["notes"],"0:0,3520,12800,1280 0:0,4800,12800,1280")
	areaBorderBox := footGeometry(`@page{@footnote{box-sizing:border-box;max-height:40px;border-top:2px solid black;padding-top:3px;padding-bottom:5px}}`,areaTwoBody,6400,6400)
	check("production footnote area: border-box cap includes the area edges",areaBorderBox["notes"],"0:0,4800,12800,1280 1:0,4800,12800,1280")
	areaCalc := footGeometry(`@page{@footnote{max-height:calc(50% + 10px)}}.note{height:30px}`,areaTwoBody,6400,6400)
	check("production footnote area: calculated cap preserves its percentage basis",areaCalc["notes"],"0:0,2560,12800,1920 0:0,4480,12800,1920")
	areaNarrow := footGeometry(`@page{@footnote{width:100px;padding-left:6px;padding-right:10px}}`,`<p>a<span class=note>N</span></p>`,6400,6400)
	check("production footnote area: content width and inline padding define the body context",areaNarrow["notes"],"0:384,5120,6400,1280")
	areaBodyWidth := footGeometry(`.note{width:50px;margin-left:10px}`,`<p>a<span class=note>N</span></p>`,6400,6400)
	check("production footnote area: a body retains its authored width and margin",areaBodyWidth["notes"],"0:640,5120,3200,1280")
	areaAbsent := footGeometry(`@page{@footnote{background:lime;border-top:2px solid black;padding:20px;max-height:1px}}`,`<p>a</p><div class=tail></div>`,6400,6400)
	check("production footnote area: no note means no area or separator",areaAbsent["area"]+areaAbsent["separator-count"]+";"+areaAbsent["tail"],"0;0:0,1280,12800,1280")
	areaPartial := footGeometry(`@page{@footnote{max-height:80px}}.note{height:auto;orphans:1;widows:2}.short{height:10px;widows:1}`,`<p>a<span class=note>a<br>b<br>c<br>d<br>e<br>f<br>g<br>h<br>i</span>b<span class="note short">M</span></p>`,6400,6400)
	check("production footnote area: a continuing body ends the accepted reservation prefix",areaPartial["notes"],"0:0,1920,12800,4480 1:0,4480,12800,1280 1:0,5760,12800,640")
	areaNegative := func() (answer map[string]string) {
		priorPages, hadPages := os.LookupEnv("NOME_LIMIT_PAGES")
		os.Setenv("NOME_LIMIT_PAGES","32")
		defer func(){if hadPages {os.Setenv("NOME_LIMIT_PAGES",priorPages)} else {os.Unsetenv("NOME_LIMIT_PAGES")};if e:=recover();e!=nil {answer=map[string]string{"notes":fmt.Sprint("panic: ",e)}}}()
		return footGeometry(`p{margin-top:-40px}`,`<p>a<span class=note>N</span></p>`,6400,6400)
	}()
	check("production footnote area: a negative-position call still owns a body and makes progress",areaNegative["notes"],"0:0,5120,12800,1280")
	// Queued auto bodies can advance on intermediate note-only pages while
	// strict policy holds the pending paragraph. Those pages ignore the cap.
	areaQueuedBody := `<p>a<span class=note>N</span>b<span class=note>M</span></p><p>c<span class="note strict">P</span></p><div class=tail></div>`
	areaQueuedLine := footGeometry(`@page{@footnote{max-height:20px}}.strict{footnote-policy:line}`,areaQueuedBody,6400,6400)
	check("production footnote area: queued bodies hold a strict line on a note-only middle page",areaQueuedLine["three-pages"],"2 2")
	check("production footnote area: a note-only middle page does not consume the pending main paragraph",areaQueuedLine["tail"],"2:0,1280,12800,1280")
	areaQueuedBlock := footGeometry(`@page{@footnote{max-height:20px}}.strict{footnote-policy:block}`,areaQueuedBody,6400,6400)
	check("production footnote area: queued bodies also hold block policy",areaQueuedBlock["three-pages"],"2 2")
	areaQueuedLong := footGeometry(`@page{@footnote{max-height:20px}}.strict{footnote-policy:line}.long{height:auto;orphans:1;widows:1}`,`<p>a<span class=note>N</span>b<span class="note long">a<br>b<br>c<br>d<br>e<br>f<br>g<br>h<br>i<br>j<br>k<br>l</span></p><p>c<span class="note strict">P</span></p><div class=tail></div>`,6400,6400)
	check("production footnote area: note-only middle pages use the physical area for continuations",areaQueuedLong["notes"],"0:0,5120,12800,1280 1:0,0,12800,6400 2:0,5120,12800,1280 3:0,5120,12800,1280")
	areaOnly := footGeometry(`@page{@footnote{max-height:20px}}.note{height:auto;orphans:1;widows:1}.note::footnote-call{content:none}`,`<p><span class=note>a<br>b<br>c<br>d<br>e<br>f<br>g<br>h<br>i<br>j<br>k<br>l</span></p>`,6400,6400)
	check("production footnote area: an initially note-only page also ignores the cap",areaOnly["notes"],"0:0,0,12800,6400 1:0,5120,12800,1280")
	areaFirstStyle := footGeometry(`@page{@footnote{max-height:60px}}@page:first{@footnote{max-height:20px}}.later{break-before:page}`,`<p>a<span class=note>N</span>b<span class=note>M</span></p><p class=later>c<span class=note>N</span>d<span class=note>M</span></p>`,6400,6400)
	check("production footnote area: first-page and later-page contexts cascade independently",areaFirstStyle["notes"],"0:0,5120,12800,1280 1:0,2560,12800,1280 1:0,3840,12800,1280 1:0,5120,12800,1280")
	// GCPM3 2.3: inline bodies share an ordinary footer paragraph. The area
	// strut is explicitly 10px; the 100px page therefore reserves one 10px
	// line for these two short bodies. Compact may choose this inline layout.
	inlineCSS := `@page{@footnote{font:10px A;line-height:10px}}.note{height:auto;footnote-display:inline}`
	inlineBody := `<p>a<span class=note>N</span>b<span class=note>M</span></p>`
	footInline := footGeometry(inlineCSS,inlineBody,6400,6400)
	check("production inline footnotes: two bodies share a footer baseline",footInline["inline-shared"],"true")
	check("production inline footnotes: both source bodies paint once",footInline["n-count"]+" "+footInline["m-count"],"1 1")
	check("production inline footnotes: calls and markers keep their shared numbers",footInline["ones"]+" "+footInline["twos"],"2 2")
	footCompact := footGeometry(inlineCSS+`.note{footnote-display:compact}`,inlineBody,6400,6400)
	check("production inline footnotes: compact places fitting bodies inline",footCompact["inline-shared"],"true")
	footInlineRoom := footGeometry(inlineCSS,`<div style="height:50px"></div>`+inlineBody+`<div class=tail></div>`,6400,6400)
	check("production inline footnotes: shared line height frees main-flow room",footInlineRoom["tail"],"0:0,4480,12800,1280")
	footInlineLong := footGeometry(inlineCSS+`@page{@footnote{max-height:20px}}.note{orphans:1;widows:1}`,`<p>a<span class=note>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N</span>b<span class=note>M</span></p>`,6400,6400)
	check("production inline footnotes: following body shares a continuing body's last line",footInlineLong["pages"],"2")
	check("production inline footnotes: continuation neither drops nor repeats source characters",footInlineLong["n-count"]+" "+footInlineLong["m-count"],"12 1")
	check("production inline footnotes: continuation never repeats the first marker",footInlineLong["ones"]+" "+footInlineLong["twos"],"2 2")
	check("production inline footnotes: continuation preserves every forced line break",footInlineLong["n-lines"],"0:2 1:10")

	footInlineImage := footGeometry(inlineCSS,`<p>a<span class=note>N<img src="note.png" width=10 height=8></span>b<span class=note>M</span></p>`,6400,6400)
	check("production inline footnotes: an inline body retains its resolved picture",footInlineImage["images"],"1")
	footInlineLink := footGeometry(inlineCSS,`<p>a<span class=note><a href="source">N</a></span>b<span class=note>M</span></p>`,6400,6400)
	check("production inline footnotes: a source link retains its page annotation",footInlineLink["link-count"],"1")
	check("production inline footnotes: source links retain their resolved URI",footInlineLink["source-uri"],"true")
	check("production inline footnotes: the body's authored background remains visible",fmt.Sprint(footInline["notes"]!=""),"true")

	// Font-table arithmetic: N=462LU and space=178LU at 10px. Three
	// four-N words fit 100px (5900LU), six fit 200px (11978LU).
	footInlineWidth := footGeometry(inlineCSS+`@page{@footnote{width:200px;max-height:20px}}@page:first{@footnote{width:100px}}.note{orphans:1;widows:1}.note::footnote-marker{content:none}`,`<p>a<span class=note>`+strings.TrimSpace(strings.Repeat("NNNN ",24))+`</span></p>`,6400,6400)
	check("production inline footnotes: continuation reflows in the actual later area width",footInlineWidth["n-lines"],"0:2 1:3")
	check("production inline footnotes: width reflow keeps every source character",footInlineWidth["n-count"],"96")

	// hmtx at 10px: digit=356LU, dot/space=178LU, N=462LU, M=533LU.
	check("production inline footnotes: backgrounds follow each inline content width",footInline["blue-widths"],"1174 1245")
	sharedPolicyBody := `<p>a<span class=note>NNNNNNNN </span>b<span class=note>MMMM </span></p><p>c<span class="note strict">P</span></p><div class=tail></div>`
	sharedPolicy := footGeometry(inlineCSS+`@page{@footnote{width:100px;max-height:10px}}.strict{footnote-policy:line}.note::footnote-marker{content:none}`,sharedPolicyBody,6400,6400)
	check("production inline footnotes: policy uses the shared prefix's actual cost",sharedPolicy["three-pages"],"1")
	check("production inline footnotes: a held strict paragraph retains its following main content",sharedPolicy["tail"],"1:0,1280,12800,1280")
	footInlineTarget := footGeometry(inlineCSS+`@page{@footnote{max-height:20px}}.note{orphans:1;widows:1}a::after{content:target-counter(url(#fn),page)}`,`<p><a href="#fn">a</a><span class=note>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N<br>N</span>b<span class=note id=fn>M</span></p>`,6400,6400)
	check("production inline footnotes: a source destination follows the deferred body",footInlineTarget["goto-page"],"1")
	check("production inline footnotes: page references read the accepted body page",footInlineTarget["twos"],"3")

	footInlineCanvas := footGeometry(inlineCSS+`body{height:100px;background:white}`,inlineBody,6400,6400)
	// D1214: body's 100px no longer fits the page's flow room once the
	// footnote area is reserved, so css-break-3 4.4 carries its remainder to
	// a second page, which paints only the canvas.
	check("production inline footnotes: document canvas paints before the footer",footInlineCanvas["paint-order"],"canvas note note canvas")

    // Break3 5.1/GCPM3 2.4: actual fragmentainer width is a measurement key.
    // N=462LU, space=178LU. A 100px area fits 3 NNNN groups per line,
    // 200px fits 6. First cap20 consumes6 groups; note-only remainder18
    // takes three wide lines. The first/later physical pages remain distinct.
    physicalFootCSS:=`@page{size:200px 100px;@footnote{font:10px A;line-height:10px;max-height:20px}}@page:first{size:100px 100px}.note{height:auto;orphans:1;widows:1}.note::footnote-marker{content:none}`
    physicalFootBody:=`<p>a<span class=note>`+strings.Repeat("NNNN ",24)+`</span></p>`
    physicalInline:=footGeometry(physicalFootCSS+`.note{footnote-display:inline}`,physicalFootBody,6400,6400)
    check("production footnote widths: first and later physical page boxes",physicalInline["box-widths"],"6400 12800")
    check("production footnote widths: inline continuation rebreaks at the later physical width",physicalInline["n-lines"],"0:2 1:3")
    physicalBlock:=footGeometry(physicalFootCSS,physicalFootBody,6400,6400)
    check("production footnote widths: block continuation rebreaks at the later physical width",physicalBlock["n-lines"],"0:2 1:3")
    check("production footnote widths: block fragments fill their own page areas",physicalBlock["notes"],"0:0,5120,6400,1280 1:0,4480,12800,1920")
    // Main line-height20: five narrow lines consume15 groups on page0;
    // the remaining9 groups need two wide lines on page1, then a20px tail.
    physicalMain:=footGeometry(physicalFootCSS,`<p>`+strings.Repeat("NNNN ",24)+`<span class=note>M</span></p><div class=tail></div>`,6400,6400)
    check("production footnote widths: main lines also use their actual physical width",physicalMain["n-lines"],"0:5 1:2")
    check("production footnote widths: main reflow retains the call and following block",physicalMain["tail"],"1:0,2560,12800,1280")
    // Page3 8.1: differing page values force a page boundary; their type
    // selectors use the physical widths each page names, not an empty name.
    namedFootCSS:=`@page narrow{size:100px 100px}@page wide{size:200px 100px}.narrow{page:narrow}.wide{page:wide}`
    namedSimple:=footGeometry(namedFootCSS,`<div class=narrow><p>a<span class=note>N</span></p></div><div class=wide><p>b<span class=note>M</span></p><div class=tail></div></div>`,6400,6400)
    check("production footnote widths: named page boundaries select their physical boxes",namedSimple["box-widths"],"6400 12800")
    check("production footnote widths: named body placements use their own page widths",namedSimple["notes"],"0:0,5120,6400,1280 1:0,5120,12800,1280")
    check("production footnote widths: named main flow resumes after the boundary",namedSimple["tail"],"1:0,1280,12800,1280")
    // CD13, Page3 8.1 with no footnote: a page name is not a footnote
    // document's alone. narrow->wide differ at a class A break point, so a
    // page break is forced and each page takes its @page size (100px=6400,
    // 200px=12800LU); the unnamed root's first page keeps the medium's
    // 12800; two narrow siblings share one page; `page:auto` forces nothing.
    namedPlain:=footGeometry(namedFootCSS,`<div class=narrow><p>a</p></div><div class=wide><p>b</p><div class=tail></div></div>`,6400,6400)
    check("named page without a footnote: differing names force a break and select their boxes",namedPlain["pages"]+" "+namedPlain["box-widths"],"2 6400 12800")
    check("named page without a footnote: the main flow resumes after the boundary",namedPlain["tail"],"1:0,1280,12800,1280")
    namedAfterRoot:=footGeometry(namedFootCSS,`<p>a</p><div class=narrow><p>b</p><div class=tail></div></div>`,6400,6400)
    check("named page without a footnote: an unnamed first page, then the named one",namedAfterRoot["pages"]+" "+namedAfterRoot["box-widths"]+" "+namedAfterRoot["tail"],"2 12800 6400 1:0,1280,6400,1280")
    // and a named element's trailing white space is no box: no third page.
    namedTrail:=footGeometry(namedFootCSS,"<div class=narrow><p>a</p></div><div class=wide><p>b</p></div>\n ",6400,6400)
    check("named page without a footnote: trailing white space adds no page",namedTrail["pages"]+" "+namedTrail["box-widths"],"2 6400 12800")
    // css-break-3 4.1/4.3: a break-after and the next sibling's
    // break-before with only white space between them are one break point
    // (the blank block is no box, D1209): two pages, not three. Without
    // the white space it was already two; a lone break-after across it too.
    brkWS:=footGeometry(``,"<div class=tail style=\"break-after:page\"></div>\n<p style=\"break-before:page\">a</p>",6400,6400)
    brkNoWS:=footGeometry(``,"<div class=tail style=\"break-after:page\"></div><p style=\"break-before:page\">a</p>",6400,6400)
    brkAfter:=footGeometry(``,"<div class=tail style=\"break-after:page\"></div>\n<p>a</p>",6400,6400)
    check("forced breaks across white space: break-after and break-before are one break",brkWS["pages"]+" "+brkWS["tail"],"2 0:0,0,12800,1280")
    check("forced breaks across white space: controls",brkNoWS["pages"]+" "+brkAfter["pages"],"2 2")
    namedWS:=footGeometry(namedFootCSS,"<div class=narrow style=\"break-after:page\"><p>a</p></div>\n<div class=wide><p>b</p></div>",6400,6400)
    check("forced breaks across white space: and a named page's forced break",namedWS["pages"]+" "+namedWS["box-widths"],"2 6400 12800")
    namedSame:=footGeometry(namedFootCSS,`<div class=narrow><p>a</p></div><div class=narrow><p>b</p></div>`,6400,6400)
    check("named page without a footnote: equal names share a page of that name",namedSame["pages"]+" "+namedSame["box-widths"],"1 6400")
    // CD21, Page3 3.1: the page background paints the whole page box --
    // the bleed area, margins included -- under the document canvas. Area
    // origin is the tape's (0,0), so the box starts at -(left,top):
    // 40px=2560LU, 10px=640LU; 200x100px=12800x6400LU. Contexts select it
    // (:left is page 1 of LTR) and so do named pages; no background, or a
    // transparent one, paints nothing (and adds no geometry section).
    pageBg:=footGeometry(`@page{size:200px 100px;margin:10px 20px 30px 40px;background:#00ff00}html{background:white}`,`<p>a</p>`,6400,6400)
    check("page background: the whole page box, margins included",pageBg["area"],"0:-2560,-640,12800,6400")
    check("page background: painted under the document canvas",pageBg["paint-order"],"area canvas")
    pageBgLeft:=footGeometry(`@page{size:200px 100px;margin:0}@page:left{background:#00ff00}.b{break-before:page}`,`<p>a</p><p class=b>b</p><p class=b>c</p>`,6400,6400)
    check("page background: a page context selects it",pageBgLeft["pages"]+" "+pageBgLeft["area"],"3 1:0,0,12800,6400")
    pageBgNamed:=footGeometry(namedFootCSS+`@page wide{margin:0;background:#00ff00}`,`<div class=narrow><p>a</p></div><div class=wide><p>b</p></div>`,6400,6400)
    check("page background: a named page selects it",pageBgNamed["area"],"1:0,0,12800,6400")
    pageBgNone:=footGeometry(`@page{size:200px 100px;background:transparent}html{background:white}`,`<p>a</p>`,6400,6400)
    check("page background: transparent paints nothing",pageBgNone["area"]+"|"+pageBgNone["paint-order"],"|canvas")
    // CD29, Page3 3.1: a page background image is "anchored within the
    // page box's padding area" (the page area: 40px,10px in) and painted
    // over the bleed area like the colour -- the whole 200x100px page box,
    // -30,0,150,75 in the content stream's points (the stream is moved
    // right by the 30pt left margin). A 40x20px picture at 10px 5px has its
    // tile at x (40+10)px = 37.5pt, y 75 - (10+5)*0.75 - 15 = 48.75pt. It
    // is over the page's colour and under the document canvas; a page
    // context selects it (:first, one page of two); no image, no pattern.
    pbiDoc:=func(css, body string) string {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/p/"
        cfg.Resolver("https",func(u string) resources.Outcome {
            if strings.HasSuffix(u,".png") { return resources.Outcome{Kind:resources.Found,Bytes:tinyPNG(40,20,2)} }
            return resources.Outcome{Kind:resources.Found,Bytes:realFont}
        })
        g:=nomeapi.New(cfg)
        return string(inflated(g.Render(`<html><head><style>`+fontCSS+`body{margin:0;font:12px A}.b{break-before:page}`+css+`</style></head><body>`+body+`</body></html>`,nomeapi.Medium{Inline:12800,FirstRoom:6400,NextRoom:6400,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()})))
    }
    pbiCSS:=`@page{size:200px 100px;margin:10px 20px 30px 40px;background:#00ff00 url(a.png) no-repeat 10px 5px}html{background:white}`
    pbi:=pbiDoc(pbiCSS,`<p>a</p>`)
    check("page background image: a tile over the whole page box, placed in the page area",fmt.Sprint(strings.Contains(pbi,"/P0 scn\n-30 0 150 75 re"),strings.Contains(pbi,"/Matrix [ 1 0 0 1 37.5 48.75 ]")),"true true")
    pbiAt,pbiColour,pbiCanvas:=strings.Index(pbi,"/P0 scn"),strings.Index(pbi,"0 0.99609375 0 rg"),strings.Index(pbi,"0.99609375 0.99609375 0.99609375 rg")
    check("page background image: over the page's colour, under the canvas",fmt.Sprint(pbiColour>=0 && pbiColour<pbiAt,pbiAt>=0 && pbiAt<pbiCanvas),"true true")
    check("page background image: a page context selects it",fmt.Sprint(strings.Count(pbiDoc(`@page{size:200px 100px}@page:first{background-image:url(a.png)}`,`<p>a</p><p class=b>b</p>`)," scn\n")),"1")
    check("page background image: none without one",fmt.Sprint(strings.Contains(pbiDoc(`@page{size:200px 100px;background:#00ff00}`,`<p>a</p>`),"/PatternType 1")),"false")
    namedAuto:=footGeometry(`.x{page:auto}`,`<p>a</p><div class=x><p>b</p><div class=tail></div></div>`,6400,6400)
    check("named page without a footnote: page auto forces no break",namedAuto["pages"]+" "+namedAuto["tail"],"1 0:0,2560,12800,1280")

    check("production footnote widths: public area dimensions follow accepted pages",physicalInline["area-widths"]+" / "+physicalInline["area-heights"],"6400 12800 / 6400 6400")
    physicalPad:=footGeometry(physicalFootCSS+`p{padding:10%}p+p{break-before:page}`,`<p>NNNN<span class=note>M</span></p><p>NNNN<span class=note>M</span></p>`,6400,6400)
    check("production footnote widths: percentage inline edges use the containing physical width",physicalPad["n-min-xs"],"0:640 1:1280")
    check("production footnote widths: percentage block edges translate the shaped baseline",physicalPad["n-min-ys"],"0:1501 1:2141")
    physicalRTL:=footGeometry(physicalFootCSS+`p{direction:rtl}`,`<p>`+strings.Repeat("NNNN ",24)+`<span class=note>M</span></p>`,6400,6400)
    check("production footnote widths: RTL paragraphs rebreak through mirrored page boundaries",physicalRTL["n-lines"],"0:5 1:2")
    check("production footnote widths: RTL lines remain at their actual page's right edge",physicalRTL["n-max-rs"],"0:6400 1:12800")
    namedContinuation:=footGeometry(physicalFootCSS+namedFootCSS,`<div class=narrow><p>a<span class=note>`+strings.Repeat("NNNN ",24)+`</span></p></div><div class=wide><p>b<span class=note>M</span></p><div class=tail></div></div>`,6400,6400)
    check("production footnote widths: a queued note rebreaks at the pending named main page",namedContinuation["n-lines"],"0:2 1:2 2:1")
    check("production footnote widths: named continuation keeps every source character once",namedContinuation["n-count"],"96")
    check("production footnote widths: named continuation retains physical frame identity",namedContinuation["box-widths"],"6400 12800 12800")

    // A named 200px area with a20px body and5px top padding reserves25px:
    // its green border box begins at100-25=75px, independent of the margin boxes.
    namedArea:=footGeometry(namedFootCSS+`@page wide{@footnote{background:#00ff00;padding-top:5px;max-height:30px}@bottom-center{content:"Wide";font:10px A}}`,`<div class=narrow><p>a<span class=note>N</span></p></div><div class=wide><p>b<span class=note>M</span></p></div>`,6400,6400)
    check("production footnote widths: named area styles use a separate context from page margins",namedArea["area"],"1:0,4800,12800,1600")

    blockCanvas:=footGeometry(`@page{@footnote{background:#00ff00;max-height:none}}body{height:100px;background:white}.note{opacity:.5}`,`<p>A<span class=note>N</span></p>`,6400,6400)
    // D1214: as above, body's remainder past the reserved area is page two.
    check("production footnote canvas: legacy block area follows the main canvas",blockCanvas["paint-order"],"canvas area note canvas")
    check("production footnote canvas: area remains outside the note opacity group",blockCanvas["area-alphas"],"255")
    check("production footnote canvas: source body stays at the physical foot",blockCanvas["notes"],"0:0,5120,12800,1280")

    blockDestination:=footGeometry(`@page{@footnote{max-height:10px}}.note{height:10px}`,`<p>a<span class=note>N</span>b<span class=note id=target>M</span><a href="#target">jump</a></p>`,6400,6400)
    check("production footnote destinations: a deferred block body owns its actual destination page",blockDestination["goto-page"],"1")
    check("production footnote destinations: the block continuation target retains its source body",blockDestination["notes"],"0:0,5760,12800,640 1:0,5760,12800,640")

    // Box Sizing3: a100% border box keeps the physical containing width;
    // its60px height includes10% paddings at each distinct width.
    physicalBorderBox:=footGeometry(physicalFootCSS+`p{width:100%;box-sizing:border-box;padding:10%;height:60px;background:#00ff00}p+p{break-before:page}`,`<p>NNNN<span class=note>M</span></p><p>NNNN<span class=note>M</span></p>`,6400,6400)
    check("production footnote widths: border-box dimensions resolve before each physical frame",physicalBorderBox["area"],"0:0,0,6400,3840 1:0,0,12800,3840")
    physicalFixedOverflow:=footGeometry(physicalFootCSS+`.note{height:20px}`,physicalFootBody,6400,6400)
    check("production footnote widths: definite bodies retain their visible overflow at a variable width",physicalFixedOverflow["n-count"]+" / "+physicalFixedOverflow["notes"],"96 / 0:0,5120,6400,1280")
    physicalUnbreakable:=footGeometry(physicalFootCSS,`<p>`+strings.Repeat("N",96)+`<span class=note>M</span></p>`,6400,6400)
    check("production footnote widths: an oversized word overflows without clearing the page boundary",physicalUnbreakable["n-count"]+" / "+physicalUnbreakable["n-min-ys"]+" / "+physicalUnbreakable["pages"],"96 / 0:861 / 1")

	// CSS Lists 3 3.5: outside markers do not consume the principal line.
	// Liberation at 12px: decimal plus suffix = 427+213+213=853 LU;
	// a bullet plus suffix = 269+213=482 LU. List content starts at 24px.
	markerSpots := func(css, body string) string {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome { return resources.Outcome{Kind: resources.Found, Bytes: realFont} })
		g := nomeapi.New(cfg)
		d := g.Expand(`<style>`+fontCSS+`body{margin:0}ol,ul{margin:0;padding-left:24px}li{font:12px A;line-height:16px;margin:0}`+css+`</style>`+body)
		d.Resolve(g)
		pr := g.Project(d, nomeapi.Medium{Inline:38400,FirstRoom:48640,NextRoom:48640,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()})
		tape := port.NewCells(); pr.DisplayList(g,d,0,tape)
		var spots, marks []string
		for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at) {
			if displaylist.DlOp(tape,at)!=displaylist.DlGlyphs(){continue}
			for k:=int32(0);k<displaylist.DlGlyphCount(tape,at);k++ {
				id:=displaylist.DlGlyphId(tape,at,k)
				if id==68 { spots=append(spots,fmt.Sprint(id,"@",displaylist.DlGlyphX(tape,at,k),",",displaylist.DlGlyphY(tape,at,k))) }; if id==20 { marks=append(marks,fmt.Sprint(id,"@",displaylist.DlGlyphX(tape,at,k),",",displaylist.DlGlyphY(tape,at,k))) }
			}
		}
		return strings.Join(append(marks,spots...)," ")
	}
	// D1208: css-text-3 4.1.2 trims collapsible spaces at a line's start;
	// a <br> starts a line, so its following source newline draws nothing.
	// Each line here holds one letter, so its last glyph's x is that letter's.
	lineStarts := func(css, body string) string {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome { return resources.Outcome{Kind: resources.Found, Bytes: realFont} })
		g := nomeapi.New(cfg)
		d := g.Expand(`<style>`+fontCSS+`body{margin:0}p{font:12px A;line-height:16px;margin:0}`+css+`</style>`+body)
		d.Resolve(g)
		pr := g.Project(d, nomeapi.Medium{Inline:38400,FirstRoom:48640,NextRoom:48640,Mode:wm.WmHorizontalTb(),Dir:wm.WmLtr()})
		tape := port.NewCells(); pr.DisplayList(g,d,0,tape)
		starts := map[int32]int32{}
		for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at) {
			if displaylist.DlOp(tape,at)!=displaylist.DlGlyphs(){continue}
			for k:=int32(0);k<displaylist.DlGlyphCount(tape,at);k++ {
				x,y:=displaylist.DlGlyphX(tape,at,k),displaylist.DlGlyphY(tape,at,k)
				if old,ok:=starts[y];!ok||x>old {starts[y]=x}
			}
		}
		ys:=[]int{};for y:=range starts {ys=append(ys,int(y))};sort.Ints(ys)
		out:=[]string{};for _,y:=range ys {out=append(out,fmt.Sprint(starts[int32(y)]))}
		return strings.Join(out," ")
	}
	check("br spaces: a source newline after a break does not indent the next line",lineStarts(``,"<p>a<br>\nb</p>"),"0 0")
	check("br spaces: nor does a space inside the next inline",lineStarts(``,"<p>a<br><span> b</span></p>"),"0 0")
	check("br spaces: nor one beside an inline with edges",lineStarts(``,"<p>a<br>\n<span style=\"padding-right:4px\">b</span></p>"),"0 0")
	check("br spaces: a preserved space after a break still indents",func() string { v:=strings.Fields(lineStarts(`p{white-space:pre-wrap}`,"<p>a<br> b</p>")); if len(v)==2&&v[1]!="0" {return "indented"}; return strings.Join(v," ") }(),"indented")

	check("list placement: outside decimal marker hangs before content",markerSpots(`li{list-style-position:outside}`,`<ol><li>a</li></ol>`),"20@683,778 68@1536,778")
	check("list placement: inside decimal marker takes inline space",markerSpots(`li{list-style-position:inside}`,`<ol><li>a</li></ol>`),"20@1536,778 68@2389,778")
	check("list placement: outside bullets leave content at the padding edge",markerSpots(`li{list-style-position:outside}`,`<ul><li>a</li></ul>`),"68@1536,778")
	check("list placement: continuation lines retain the content origin",markerSpots(`li{list-style-position:outside;width:30px}`,`<ol><li>aaaa aaaa</li></ol>`),"20@683,778 68@1536,778 68@1963,778 68@2390,778 68@2817,778 68@1536,1802 68@1963,1802 68@2390,1802 68@2817,1802")
	check("list placement: suppression keeps the same content origin",markerSpots(`li{list-style-type:none}`,`<ol><li>a</li></ol>`),"68@1536,778")
	check("list placement: an RTL marker hangs at inline start",markerSpots(`ol{direction:rtl;padding:0 24px 0 0}`,`<ol><li>a</li></ol>`),"20@37290,778 68@36437,778")
	check("list placement: RTL decimal digits retain their internal order",markerSpots(`ol{direction:rtl;padding:0 24px 0 0}`,`<ol start=12><li>a</li></ol>`),"20@37290,778 68@36437,778")
	// D1137: CSS Break 3 5.2; Chrome PDF confirms a 16px leading margin
	// survives forced breaks, is truncated at overflow and is not cloned.
	// At 32px/40px the measured baseline is 1990 LU; 16px adds 1024 LU.
	forcedMargins := func(body string) string {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome { return resources.Outcome{Kind: resources.Found, Bytes: realFont} })
		g := nomeapi.New(cfg)
		d := g.Expand(`<style>` + fontCSS + `html{font:32px A;line-height:40px}body,p,section,div{margin:0}.heading{margin-top:16px}</style>` + body)
		d.Resolve(g)
		pr := g.Project(d, nomeapi.Medium{Inline: 12800, FirstRoom: 6400, NextRoom: 6400, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})
		spots := []string{fmt.Sprint(pr.Pages())}
		for page := int32(0); page < pr.Pages(); page++ {
			tape := port.NewCells()
			pr.DisplayList(g, d, page, tape)
			for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
				if displaylist.DlOp(tape, at) != displaylist.DlGlyphs() {
					continue
				}
				for k := int32(0); k < displaylist.DlGlyphCount(tape, at); k++ {
					id := displaylist.DlGlyphId(tape, at, k)
					if id >= 68 && id <= 72 {
						spots = append(spots, fmt.Sprintf("%d:%d@%d", page, id, displaylist.DlGlyphY(tape, at, k)))
					}
				}
			}
		}
		return strings.Join(spots, " ")
	}
	const forcedHeading = `<p class=heading>b</p><p>c</p>`
	const forcedResult = "2 0:68@1990 1:69@3014 1:70@5574"
	check("forced margins: collapsed heading margin survives section break before", forcedMargins(`<p>a</p><section style="break-before:page">`+forcedHeading+`</section>`), forcedResult)
	check("forced margins: a direct paragraph retains its leading margin", forcedMargins(`<p>a</p><p class=heading style="break-before:page">b</p><p>c</p>`), forcedResult)
	check("forced margins: break after preserves the following leading margin", forcedMargins(`<p style="break-after:page">a</p><section>`+forcedHeading+`</section>`), forcedResult)
	check("forced margins: nested continued ancestors retain the margin once", forcedMargins(`<div><p>a</p><div><section style="break-before:page">`+forcedHeading+`</section></div></div>`), forcedResult)
	check("forced margins: the preceding trailing margin is truncated", forcedMargins(`<p style="margin-bottom:30px;break-after:page">a</p><section>`+forcedHeading+`</section>`), forcedResult)
	check("forced margins: continuation of the forced section does not clone its margin", forcedMargins(`<p>a</p><section style="break-before:page">`+forcedHeading+`<p>d</p><p>e</p></section>`), "3 0:68@1990 1:69@3014 1:70@5574 2:71@1990 2:72@4550")
	check("forced margins: explicit section margin is retained once", forcedMargins(`<p>a</p><section style="break-before:page;margin-top:16px"><p>b</p><p>c</p><p>d</p><p>e</p></section>`), "3 0:68@1990 1:69@3014 1:70@5574 2:71@1990 2:72@4550")
	check("forced margins: a second forced break does not repeat the ancestor margin", forcedMargins(`<p>a</p><section style="break-before:page;margin-top:16px"><p>b</p><p>c</p><p style="break-before:page">d</p><p>e</p></section>`), "3 0:68@1990 1:69@3014 1:70@5574 2:71@1990 2:72@4550")
	check("forced margins: unforced overflow truncates the leading margin", forcedMargins(`<p style="height:80px">a</p><section><p class=heading>b</p></section>`), "2 0:68@1990 1:69@1990")
	check("forced margins: ordinary first page margins still collapse", forcedMargins(`<section style="margin-top:24px"><p class=heading>b</p></section>`), "1 0:69@3526")
	// D1133, CSS Text 3 5: accumulated advance rounding must not make an
	// overflowing word fit. hb-shape at UPEM: 91494*12/2048=536.09765625px;
	// per-glyph LU rounding incorrectly made it 535.921875px. Chrome: 2 lines.
	const scheduleText = "Copy is due on 2 November; first proofs follow on 9 November and final files on 16 November."
	check("wrapping precision: the realistic schedule overflows 536px",
		fmt.Sprint(lc(`<style>`+fontCSS+`p{font:12px A;line-height:16px;width:536px}</style><p>`+scheduleText+`</p>`)), "[2]")
	check("wrapping precision: cached repeated paragraphs preserve fractional widths",
		fmt.Sprint(lc(`<style>`+fontCSS+`p{font:12px A;line-height:16px;width:536px}</style><p>`+scheduleText+`</p><p>`+scheduleText+`</p>`)), "[2 2]")
	check("wrapping precision: an uncached RTL schedule retains fractional widths",
		fmt.Sprint(lc(`<style>`+fontCSS+`p{font:12px A;line-height:16px;width:536.625px;direction:rtl;unicode-bidi:bidi-override}</style><p>`+scheduleText+`</p>`)), "[2]")
	check("wrapping precision: sub-unit quantization does not create a break",
		fmt.Sprint(lc(`<style>`+fontCSS+`p{font:12px A;line-height:16px;width:6.65625px;word-break:break-all}</style><p>ii</p>`)), "[1]")
	check("wrapping precision: hyphens none uses the same measured widths",
		fmt.Sprint(lc(`<style>`+fontCSS+`p{font:12px A;line-height:16px;width:536px;hyphens:none}</style><p>`+scheduleText+`</p>`)), "[2]")
	check("wrapping precision: the schedule fits when 537px is available",
		fmt.Sprint(lc(`<style>`+fontCSS+`p{font:12px A;line-height:16px;width:537px}</style><p>`+scheduleText+`</p>`)), "[1]")
	// D1231 (CD1), css-sizing-3 5.1: the max-content size is the width with no
	// soft wrap, so a box sized at it holds its text on one line. The
	// intrinsic measure read the width index before D1133's fractions went in
	// and the breaker read it after, so the widest line came out short and a
	// shrink-to-fit box, a float
	// or a flex item (css-flexbox-1 9.2 3E: its max-content) wrapped its last
	// word: 34299 LU and two lines, where the breaker's line is 34310. Each
	// size is the larger of the two readings: `schedule` is 3329 refined and
	// 3328 painted, `November;` 4011 refined and 4012 painted.
	// Blue fills `x,y,w,h` in LU; a line is 16px (1024); the inline-block sits
	// on its line's baseline.
	{
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome { return resources.Outcome{Kind: resources.Found, Bytes: realFont} })
		g := nomeapi.New(cfg)
		med := nomeapi.Medium{Inline: 51200, FirstRoom: 51200, NextRoom: 51200, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}
		blue := func(body string) string {
			d := g.Expand(`<style>` + fontCSS + `body{margin:0}p{margin:0;font:12px A;line-height:16px}.b{background:blue}</style>` + body)
			d.Resolve(g)
			pr := g.Project(d, med)
			t := port.NewCells()
			pr.DisplayList(g, d, 0, t)
			var out []string
			for a := int32(0); a < port.CellsLen(t); a = displaylist.DlNext(t, a) {
				if displaylist.DlOp(t, a) != displaylist.DlFill() || displaylist.DlFillColour(t, a) != -16776961 {
					continue
				}
				p := displaylist.DlFillPathAt(t, a)
				out = append(out, fmt.Sprint(port.CellsAt(t, p+2), ",", port.CellsAt(t, p+3), ",", port.CellsAt(t, p+6)-port.CellsAt(t, p+2), ",", port.CellsAt(t, p+7)-port.CellsAt(t, p+3)))
			}
			return strings.Join(out, " ")
		}
		check("wrapping precision: a box at its max-content keeps its one line",
			blue(`<p class=b style="display:inline-block">`+scheduleText+`</p>`)+" "+blue(`<p class=b style="float:left">`+scheduleText+`</p>`)+" "+blue(`<div style="display:flex"><p class=b>`+scheduleText+`</p></div>`),
			"0,149,34310,1024 0,0,34310,1024 0,0,34310,1024")
		check("wrapping precision: and after a forced break",
			blue(`<p class=b style="display:inline-block">ab<br>`+scheduleText+`</p>`)+" "+blue(`<p class=b style="display:inline-block">`+scheduleText+` <br>ab</p>`)+" "+blue(`<p class=b style="display:inline-block;white-space:pre-wrap">`+scheduleText+`   <br>ab</p>`), "0,0,34310,2048 0,0,34310,2048 0,0,34950,2048")
		check("wrapping precision: and at its min-content its widest word, whichever reading is wider",
			blue(`<div style="width:0"><p class=b style="display:inline-block">schedule schedule</p></div>`)+" "+blue(`<div style="width:0"><p class=b style="display:inline-block">`+scheduleText+`</p></div>`), "0,0,3329,2048 0,0,4012,10240")
	}
	// AND THE TEXT PASS MEASURES EVERY PARAGRAPH'S INTRINSIC SIZES (D938):
	// `intr` went into layout empty, so every min- and max-content size was
	// nought. `hello world` is as wide as `hello` at its minimum and as both
	// words and the space at its maximum.
	{
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		doc := g.Expand(`<html><head><style>` + fontCSS +
			`p{font:16px A;line-height:20px;width:400px}</style></head><body><p>hello world</p></body></html>`)
		doc.Resolve(g)
		facts, model := port.NewCells(), port.NewCells()
		doc.LayoutFacts(g, facts, model)
		lines, heights, intr := port.NewCells(), port.NewCells(), port.NewCells()
		doc.TextPass(g, facts, model, lines, heights, port.NewCells(), port.NewCells(),
			port.NewCells(), port.NewCells(), intr, 25600, wm.WmLtr())
		best := ""
		for b := int32(0); b < doc.BoxCount(g); b++ {
			if blocklayout.BlLineCount(lines, b) > 0 {
				mn := blocklayout.BlInAt(intr, b, blocklayout.BlInMin())
				mx := blocklayout.BlInAt(intr, b, blocklayout.BlInMax())
				best = fmt.Sprint(mn > 0, mx > mn)
			}
		}
		check("a paragraph's min-content is a word and its max-content the line",
			best, "true true")
	}
	// ONE SHORT PARAGRAPH IS ONE LINE.
	check("a paragraph is broken into lines",
		fmt.Sprint(lc(`<html><head><style>`+fontCSS+
			`p{font:16px A;line-height:20px;width:400px}`+
			`</style></head><body><p>hello</p></body></html>`)),
		"[1]")
	// AND A NARROW ONE IS MANY, which is the row that says the SHAPER ran: the
	// break needs glyph advances, and a paragraph measured without them is one
	// line however narrow the box.
	many := lc(`<html><head><style>` + fontCSS +
		`p{font:16px A;line-height:20px;width:60px}` +
		`</style></head><body>` +
		`<p>one two three four five six seven eight</p></body></html>`)
	check("and a narrow paragraph is broken into several",
		fmt.Sprint(len(many) == 1 && many[0] > 3), "true")
	// AND THE FONT SIZE CHANGES WHERE IT BREAKS, which is the row that says the
	// advances reach the breaker in LAYOUT UNITS and not in font units. The same
	// words in the same box at twice the size take about twice as many lines; a
	// breaker comparing font units against a layout-unit width would answer the
	// same count for every size, because the advances would not have moved.
	atSize := func(px string) []int32 {
		return lc(`<html><head><style>` + fontCSS +
			`p{font:` + px + ` A;line-height:20px;width:200px}` +
			`</style></head><body>` +
			`<p>one two three four five six seven eight nine ten</p>` +
			`</body></html>`)
	}
	small, big := atSize("8px"), atSize("32px")
	check("and the font size changes where a line breaks",
		fmt.Sprint(len(small) == 1 && len(big) == 1 && big[0] > small[0]),
		"true")
	// AND THREE PARAGRAPHS ARE THREE, each measured on its own -- the loop over
	// paragraphs is the whole reason this stage is the host's.
	check("and every paragraph is measured",
		fmt.Sprint(lc(`<html><head><style>`+fontCSS+
			`p{font:16px A;line-height:20px;width:400px}`+
			`</style></head><body><p>one</p><p>two</p><p>three</p>`+
			`</body></html>`)),
		"[1 1 1]")
	// AND A BOX THAT HOLDS BLOCKS IS NOT A PARAGRAPH, which is the question
	// `pa-context` asks: a `<div>` wrapping two paragraphs establishes no inline
	// formatting context of its own, so there are two line counts and not three.
	check("and a box holding blocks is not measured as a paragraph",
		fmt.Sprint(lc(`<html><head><style>`+fontCSS+
			`p{font:16px A;line-height:20px;width:400px}`+
			`div{font:16px A;line-height:20px}`+
			`</style></head><body><div><p>one</p><p>two</p></div>`+
			`</body></html>`)),
		"[1 1]")

	// AND A PARAGRAPH BREAKS ACROSS PAGES, which is what the TEXT stage was for
	// and is the first time text reaches pagination. Eight lines at 20px in a page
	// two lines tall: `rd-break` asks `bl-layout` for as many lines as the room
	// holds and takes the token for the rest, which is the path `fg-fill` had no
	// way to reach.
	txtPages := func(html string, room int32) int32 {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		doc := g.Expand(html)
		doc.Resolve(g)
		return g.Project(doc, nomeapi.Medium{Inline: 25600, FirstRoom: room,
			NextRoom: room, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}).Pages()
	}
	//
	// AND IT DOES: eight lines of 20px in a room 40px tall is TWO LINES A PAGE and
	// four pages. This row said `does not break across pages yet` and `1` one
	// slice ago, written that way so that landing it would fail rather than need
	// reading -- which is the second time in two slices that a boundary written as
	// a NUMBER did its job.
	check("and a paragraph of many lines breaks across pages",
		fmt.Sprint(txtPages(`<html><head><style>`+fontCSS+
			`body{margin:0}p{margin:0;font:16px A;line-height:20px;width:60px}`+
			`</style></head><body>`+
			`<p>one two three four five six seven eight</p></body></html>`,
			2560)), "4")
	// AND A DECLARED HEIGHT DOES NOT ADD A PAGE, which is not what I expected and
	// is worth a row for that reason. A paragraph declared 200px tall whose lines
	// are 160px is FOUR pages and not five: once a paragraph breaks, every fragment
	// is as tall as the LINES IT TOOK -- `bl-para-size` says so -- and the
	// declaration is the overflow rather than a fifth fragment of empty space.
	//
	// SO THE `auto` GUARD ON THE MODEL WRITE IS UNOBSERVABLE HERE, and the mutation
	// that removes it survives. It is kept because it is still RIGHT: the model's
	// height is what an intrinsic-sizing or overflow reader would ask for, and
	// clobbering a declared value would be wrong for them even though fragmentation
	// cannot tell. Whether the trailing empty fragment should exist is a question
	// about css-break-3 and not about this pass -- parked, not answered.
	check("and a declared height taller than the lines adds no page",
		fmt.Sprint(txtPages(`<html><head><style>`+fontCSS+
			`body{margin:0}`+
			`p{margin:0;font:16px A;line-height:20px;width:60px;height:200px}`+
			`</style></head><body>`+
			`<p>one two three four five six seven eight</p></body></html>`,
			2560)), "4")
	// AND A ROOM THAT HOLDS THEM ALL IS ONE PAGE, so the row above is about the
	// ROOM and not about the paragraph.
	check("and a room that holds every line is one page",
		fmt.Sprint(txtPages(`<html><head><style>`+fontCSS+
			`body{margin:0}p{margin:0;font:16px A;line-height:20px;width:60px}`+
			`</style></head><body>`+
			`<p>one two three four five six seven eight</p></body></html>`,
			64000)), "1")
	// AND A SHARED STYLE KEEPS ITS OWN WRITER (D1091): the two paragraphs are
	// one style class, so the second takes the first's computed-text rows
	// (`nome.styleshare`) -- and its inherited `line-height: 200%` is still
	// computed where it was WRITTEN, the div's 20px, so 40px a line and the
	// second paragraph does not fit a 70px page. A copy that named the
	// paragraph itself as the writer would read 200% of 10px, and one page.
	check("and a paragraph sharing a style computes an inherited percentage where it was written",
		fmt.Sprint(txtPages(`<html><head><style>`+fontCSS+
			`body,p{margin:0}div{font:20px A;line-height:200%}`+
			`p{font-size:10px;width:60px}`+
			`</style></head><body><div><p>hi</p><p>hi</p></div></body></html>`,
			4480)), "2")

	// B1: a paragraph with no author font now measures using bundled Tinos.
	check("bundled fonts: no author font face measures a paragraph",
		fmt.Sprint(len(lc(`<html><head><style>`+
			`p{line-height:20px;width:60px}</style></head><body>`+
			`<p>one two three four five six seven eight</p></body></html>`))),
		"1")
	// D1130 closes D829's former normal-line-height boundary: textfaces now
	// supplies the per-box metrics before tp-paragraph runs (CSS 2.1 10.8.1).
	// This counts measured paragraphs, not lines; the body has one paragraph.
	check("and a paragraph whose line-height is normal uses its face metrics",
		fmt.Sprint(len(lc(`<html><head><style>`+fontCSS+
			`p{font:16px A;width:60px}</style></head><body>`+
			`<p>one two three four five six seven eight</p></body></html>`))),
		"1")

	// AND GLYPH RUNS, which is the third phase the producer answers and the only
	// one whose operands cannot be derived from geometry: a fill comes out of a
	// rectangle, and which glyph goes where comes out of the shaper and nothing
	// else. THE TEXT STAGE KEEPS ITS RUNS NOW -- it shaped and broke and threw
	// both away until this slice.
	dlText := func(html string, page int32) *port.Cells {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/f/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		doc := g.Expand(html)
		doc.Resolve(g)
		pr := g.Project(doc, nomeapi.Medium{
			Inline: 25600, FirstRoom: 25600, NextRoom: 25600,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		})
		tape := port.NewCells()
		pr.DisplayList(g, doc, page, tape)
		return tape
	}
	// Cell vertical-align consumes the row's extra height, not an inline
	// font's x-height: (60 - 20) / 2 = 20px below the top-aligned peer.
	{
		tape := dlText(`<html><head><style>`+fontCSS+`body{margin:0;display:contents}table{width:200px;table-layout:fixed;border-spacing:0}td{font:16px A;line-height:20px;padding:0;vertical-align:top}#a{height:20px;vertical-align:middle;color:red}#b{height:60px;color:blue}</style></head><body><table><tr><td id=a>a</td><td id=b>b</td></tr></table></body></html>`, 0)
		ya, yb := int32(-9999), int32(-9999)
		for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
			if displaylist.DlOp(tape, at) != displaylist.DlGlyphs() {
				continue
			}
			if displaylist.DlGlyphColour(tape, at) == -65536 {
				ya = displaylist.DlGlyphY(tape, at, 0)
			}
			if displaylist.DlGlyphColour(tape, at) == -16776961 {
				yb = displaylist.DlGlyphY(tape, at, 0)
			}
		}
		check("production tables: middle shifts a cell's own paragraph", fmt.Sprint(ya-yb), "1280")
	}
	// Each repeated group reuses its original paragraph windows, including
	// nested blocks. The 40px frame leaves one 200px body row per 400px page.
	repeatHTML := `<html lang="en"><head><title>Repeated table</title><style>` + fontCSS + `html{font:12px A;line-height:20px}body{margin:0;display:contents}table{width:200px;table-layout:fixed;border-spacing:0}td,th{padding:0}p{margin:0;font:12px A;line-height:20px}thead p{color:red}tfoot p{color:blue}tbody td{height:200px}</style></head><body><table><thead><tr><th colspan=2><p>Head</p><p>Code</p></th></tr></thead><tbody><tr><td>A</td><td>B</td></tr><tr><td>C</td><td>D</td></tr><tr><td>E</td><td>F</td></tr></tbody><tfoot><tr><td colspan=2><p>Sum</p></td></tr></tfoot></table></body></html>`
	for page := int32(0); page < 3; page++ {
		tape := dlText(repeatHTML, page)
		red, blue := int32(0), int32(0)
		for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
			if displaylist.DlOp(tape, at) == displaylist.DlGlyphs() {
				if displaylist.DlGlyphColour(tape, at) == -65536 {
					red += displaylist.DlGlyphCount(tape, at)
				}
				if displaylist.DlGlyphColour(tape, at) == -16776961 {
					blue += displaylist.DlGlyphCount(tape, at)
				}
			}
		}
		check(fmt.Sprintf("production tables: nested repeated paragraph glyphs on page %d", page), fmt.Sprint(red, blue), "8 3")
	}
	tapeTxt := dlText(`<html><head><style>`+fontCSS+
		`body{margin:0;display:contents}`+
		`p{font:16px A;line-height:20px;width:400px;margin:0;color:#ff0000}`+
		`</style></head><body><p>hello</p></body></html>`, 0)
	check("a paragraph's text becomes a glyph run",
		fmt.Sprint(displaylist.DlCount(tapeTxt)), "1")
	check("and the tape walks",
		fmt.Sprint(displaylist.DlWalkable(tapeTxt)), "1")
	check("and it is a glyph run",
		fmt.Sprint(displaylist.DlOp(tapeTxt, 0)), "2")
	// FIVE GLYPHS FOR FIVE LETTERS, which is the row that says the SHAPER's
	// buffer reached the tape rather than a count of characters: `hello` is five
	// codepoints and five glyphs in this font.
	check("and it carries one glyph per letter",
		fmt.Sprint(displaylist.DlGlyphCount(tapeTxt, 0)), "5")
	check("and the colour is the element's own",
		fmt.Sprint(displaylist.DlGlyphColour(tapeTxt, 0)), "-65536")
	check("and the size is the used font size",
		fmt.Sprint(displaylist.DlGlyphSize(tapeTxt, 0)), "1024")
	// AND THE GLYPHS ADVANCE, which is the row that says the buffer's advances
	// reached it in LAYOUT UNITS (D838): a second glyph at the same x as the
	// first is a run with no pen in it, and one a thousand units along is a run
	// still in font units.
	pen0 := displaylist.DlGlyphX(tapeTxt, 0, 0)
	pen1 := displaylist.DlGlyphX(tapeTxt, 0, 1)
	check("and the pen moves between two glyphs",
		fmt.Sprint(pen1 > pen0 && pen1-pen0 < 1024), "true")
	// AND THE BASELINE IS BELOW THE LINE'S TOP, which is where a glyph origin
	// sits: `lb-above` down from the box's top, which for a 20px line box and a
	// font whose ascent is most of its em is between the two.
	y := displaylist.DlGlyphY(tapeTxt, 0, 0)
	check("and the baseline is inside the first line box",
		fmt.Sprint(y > 0 && y <= 20*64), "true")
	// AND A PARAGRAPH OF TWO LINES IS TWO RUNS, each on its own baseline -- which
	// is the row that says a run is a LINE and not a paragraph.
	tapeTwo := dlText(`<html><head><style>`+fontCSS+
		`body{margin:0;display:contents}`+
		`p{font:16px A;line-height:20px;width:60px;margin:0;color:#0000ff}`+
		`</style></head><body><p>one two three four</p></body></html>`, 0)
	twoLines := displaylist.DlCount(tapeTwo)
	check("and a paragraph that wraps is a run a line",
		fmt.Sprint(twoLines > 1), "true")
	second := displaylist.DlNext(tapeTwo, 0)
	check("and the second line's baseline is a line box lower",
		fmt.Sprint(displaylist.DlGlyphY(tapeTwo, second, 0)-
			displaylist.DlGlyphY(tapeTwo, 0, 0)), "1280")
	// AND A PARAGRAPH WITH NO FONT PAINTS NO TEXT, which is the same boundary the
	// TEXT stage states: nome has no system font source, so a document that
	// resolved no face has no glyphs to place. Not one guessed glyph.
	g2 := nomeapi.New(nomeapi.NewConfig())
	d2 := g2.Expand(`<html><head><style>body{margin:0;display:contents}` +
		`p{line-height:20px;width:400px;margin:0;color:#ff0000}` +
		`</style></head><body><p>hello</p></body></html>`)
	pr2 := g2.Project(d2, nomeapi.Medium{
		Inline: 25600, FirstRoom: 25600, NextRoom: 25600,
		Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
	})
	tapeNoFont := port.NewCells()
	pr2.DisplayList(g2, d2, 0, tapeNoFont)
	check("and an unresolved paragraph paints no text",
		fmt.Sprint(displaylist.DlCount(tapeNoFont)), "0")
	d2.Resolve(g2)
	bundledProjection := g2.Project(d2, nomeapi.Medium{Inline: 25600, FirstRoom: 25600, NextRoom: 25600, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})
	bundledTape := port.NewCells()
	bundledProjection.DisplayList(g2, d2, 0, bundledTape)
	hasBundledGlyphs := false
	for a := int32(0); a < port.CellsLen(bundledTape); a = displaylist.DlNext(bundledTape, a) {
		op := displaylist.DlOp(bundledTape, a)
		if (op == displaylist.DlGlyphs() || op == 29) && displaylist.DlGlyphCount(bundledTape, a) > 0 {
			hasBundledGlyphs = true
		}
	}
	check("bundled fonts: resolved no-author-font paragraph paints text", fmt.Sprint(hasBundledGlyphs), "true")
	// AND A BACKGROUND IS PAINTED BEFORE THE TEXT, which is Appendix E's step 2
	// before its step 7 and the row that says one walk serves every phase.
	tapeBoth2 := dlText(`<html><head><style>`+fontCSS+
		`body{margin:0;display:contents}`+
		`p{font:16px A;line-height:20px;width:400px;margin:0;`+
		`color:#0000ff;background-color:#00ff00}`+
		`</style></head><body><p>hi</p></body></html>`, 0)
	check("and a background comes before the text that sits on it",
		fmt.Sprint(displaylist.DlOp(tapeBoth2, 0))+" "+
			fmt.Sprint(displaylist.DlOp(tapeBoth2,
				displaylist.DlNext(tapeBoth2, 0))), "1 2")

	// AND IMAGES, the last phase `nome.paint` emits that the producer had no
	// answer for. A REPLACED ELEMENT'S CONTENT and not a background image: a
	// background is a LATTICE and a tape of one command per tile is a decision
	// nothing has forced yet.
	dlImg := func(html string, page int32) *port.Cells {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/i/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(40, 20)}
		})
		g := nomeapi.New(cfg)
		doc := g.Expand(html)
		doc.Resolve(g)
		pr := g.Project(doc, nomeapi.Medium{
			Inline: 25600, FirstRoom: 25600, NextRoom: 25600,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		})
		tape := port.NewCells()
		pr.DisplayList(g, doc, page, tape)
		return tape
	}
	tapeImg := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`img{display:block;margin:0;width:80px;height:40px}`+
		`</style></head><body><img src=p.png></body></html>`, 0)
	check("a replaced element's image becomes one command",
		fmt.Sprint(displaylist.DlCount(tapeImg)), "1")
	check("and the tape walks",
		fmt.Sprint(displaylist.DlWalkable(tapeImg)), "1")
	check("and it is an image", fmt.Sprint(displaylist.DlOp(tapeImg, 0)), "3")
	// `object-fit: fill` IS THE INITIAL VALUE, so a 40 by 20 picture in an 80 by
	// 40 box is STRETCHED to the box -- which is the row that says the content
	// box reached `of-place` and not the natural size.
	check("and `fill` stretches it to the content box",
		fmt.Sprint(displaylist.DlImageW(tapeImg, 0))+" "+
			fmt.Sprint(displaylist.DlImageH(tapeImg, 0)), "5120 2560")
	// AND `object-fit: none` IS ITS NATURAL SIZE, CENTRED, which is
	// `object-position`'s initial `50% 50%` doing its job: a 40 by 20 picture in
	// an 80 by 40 box leaves 40 by 20 of room, so it starts 20 by 10 in.
	tapeNone2 := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`img{display:block;margin:0;width:80px;height:40px;object-fit:none}`+
		`</style></head><body><img src=p.png></body></html>`, 0)
	check("and `none` is its natural size",
		fmt.Sprint(displaylist.DlImageW(tapeNone2, 0))+" "+
			fmt.Sprint(displaylist.DlImageH(tapeNone2, 0)), "2560 1280")
	check("centred, because `object-position` starts at fifty per cent",
		fmt.Sprint(displaylist.DlImageX(tapeNone2, 0))+" "+
			fmt.Sprint(displaylist.DlImageY(tapeNone2, 0)), "1280 640")
	// AND `object-position` MOVES IT, which is the row that says the property is
	// read at all: `left top` puts the picture in the corner.
	tapeCorner := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`img{display:block;margin:0;width:80px;height:40px;object-fit:none;`+
		`object-position:left top}`+
		`</style></head><body><img src=p.png></body></html>`, 0)
	check("and `left top` puts it in the corner",
		fmt.Sprint(displaylist.DlImageX(tapeCorner, 0))+" "+
			fmt.Sprint(displaylist.DlImageY(tapeCorner, 0)), "0 0")
	// AND THE CONTENT BOX IS INSIDE THE BORDER BOX, which is the third of the
	// three additions: a 10px border and a 5px padding move the picture 15px in
	// on each axis, where the fragment's own origin has not moved.
	tapeInset := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`img{display:block;margin:0;width:80px;height:40px;object-fit:none;`+
		`object-position:left top;border:10px solid #ff0000;padding:5px}`+
		`</style></head><body><img src=p.png></body></html>`, 0)
	// THE IMAGE IS NOT THE FIRST COMMAND HERE, because the four border bands come
	// before it -- Appendix E's step 4 before its step 6 -- so the tape is walked
	// to the image rather than read at nought.
	imgAt := int32(-1)
	for at := int32(0); at < port.CellsLen(tapeInset); at =
		displaylist.DlNext(tapeInset, at) {
		if displaylist.DlOp(tapeInset, at) == displaylist.DlImage() {
			imgAt = at
			break
		}
	}
	check("and the bands come before the picture",
		fmt.Sprint(displaylist.DlCount(tapeInset))+" "+fmt.Sprint(imgAt > 0),
		"5 true")
	check("and a border and a padding move it in by their sum",
		fmt.Sprint(displaylist.DlImageX(tapeInset, imgAt)), "960")
	// AND AN ELEMENT WITH NO IMAGE IS NO COMMAND, which is the same `-1` every
	// other arena uses: a `<div>` is not a replaced element.
	tapeNoImg := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:80px;height:40px}`+
		`</style></head><body><div></div></body></html>`, 0)
	check("and an element with no image paints nothing",
		fmt.Sprint(displaylist.DlCount(tapeNoImg)), "0")
	// AND A BACKGROUND IMAGE IS ONE TILE COMMAND, which is the row that replaced
	// a boundary: until D841 this asserted NOUGHT, and landing the lattice failed
	// it rather than needing a paragraph read. The fifth time that has worked.
	tapeBgImg := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:80px;height:40px;background-image:url(p.png)}`+
		`</style></head><body><div></div></body></html>`, 0)
	check("and a background image is one tile command",
		fmt.Sprint(displaylist.DlCount(tapeBgImg)), "1")
	check("which is a tile", fmt.Sprint(displaylist.DlOp(tapeBgImg, 0)), "6")
	// A 40 BY 20 PICTURE AT ITS NATURAL SIZE, repeated: `background-size`'s
	// initial value is `auto`, which §2.9 resolves to the image's own size, and
	// `background-repeat`'s is `repeat`, which makes the step the tile.
	check("whose tile is the image's natural size",
		fmt.Sprint(displaylist.DlTileTw(tapeBgImg, 0))+" "+
			fmt.Sprint(displaylist.DlTileTh(tapeBgImg, 0)), "2560 1280")
	check("and whose step is the tile, because `repeat` is the initial value",
		fmt.Sprint(displaylist.DlTileSx(tapeBgImg, 0))+" "+
			fmt.Sprint(displaylist.DlTileSy(tapeBgImg, 0)), "2560 1280")
	check("and whose painted area is the border box",
		fmt.Sprint(displaylist.DlTileW(tapeBgImg, 0))+" "+
			fmt.Sprint(displaylist.DlTileH(tapeBgImg, 0)), "5120 2560")
	// AND `no-repeat` IS A TILE WITH NO STEP, not an image command: one shape for
	// a consumer to read rather than two depending on a property.
	tapeOnce := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:80px;height:40px;background-image:url(p.png);`+
		`background-repeat:no-repeat}`+
		`</style></head><body><div></div></body></html>`, 0)
	check("and `no-repeat` is a tile with no step",
		fmt.Sprint(displaylist.DlOp(tapeOnce, 0))+" "+
			fmt.Sprint(displaylist.DlTileSx(tapeOnce, 0))+" "+
			fmt.Sprint(displaylist.DlTileSy(tapeOnce, 0)), "6 0 0")
	// AND `background-size` IS READ, and the box has to be BIGGER THAN THE IMAGE
	// for the row to say so -- which a surviving mutation established after I had
	// written the opposite in this comment. `auto` is the picture's natural size,
	// so any box in which `contain` also gives the natural size proves nothing: a
	// 40 by 20 picture in a 40-wide box is 40 by 20 under both. A 160 by 160 box
	// makes `contain` 160 by 80 and `auto` still 40 by 20.
	tapeContain := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:160px;height:160px;background-image:url(p.png);`+
		`background-size:contain}`+
		`</style></head><body><div></div></body></html>`, 0)
	check("and `background-size: contain` fills an axis and keeps the ratio",
		fmt.Sprint(displaylist.DlTileTw(tapeContain, 0))+" "+
			fmt.Sprint(displaylist.DlTileTh(tapeContain, 0)), "10240 5120")
	// AND THE SAME BOX WITH NO `background-size` IS THE NATURAL SIZE, which is the
	// other half: one row asserting a number could be a number arrived at anyhow.
	tapeAuto := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:160px;height:160px;background-image:url(p.png)}`+
		`</style></head><body><div></div></body></html>`, 0)
	check("where `auto` is the picture's own size in the same box",
		fmt.Sprint(displaylist.DlTileTw(tapeAuto, 0))+" "+
			fmt.Sprint(displaylist.DlTileTh(tapeAuto, 0)), "2560 1280")
	// AND ONE VALUE SIZES THE FIRST AXIS AND LEAVES THE SECOND `auto`, which §2.9
	// says outright and which is NOT `the same value twice`: a 40 by 20 picture
	// given a width of 100px is 50px tall, because `auto` in one axis uses the
	// image's own ratio. A second surviving mutation asked for this row.
	tapeOneValue := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:160px;height:160px;background-image:url(p.png);`+
		`background-size:100px}`+
		`</style></head><body><div></div></body></html>`, 0)
	check("and one `background-size` value leaves the other axis `auto`",
		fmt.Sprint(displaylist.DlTileTw(tapeOneValue, 0))+" "+
			fmt.Sprint(displaylist.DlTileTh(tapeOneValue, 0)), "6400 3200")
	// AND AN `em` IN A BACKGROUND IS THE ELEMENT'S (D903): `background-size` and
	// `background-position` were resolved against the root's font size, so
	// `5em` in a 20px element was 80px.
	bgEm := func(decl string) *port.Cells {
		return dlImg(`<html><head><style>body{margin:0;display:contents}`+
			`div{margin:0;font-size:20px;width:160px;height:160px;`+
			`background-image:url(p.png);background-repeat:no-repeat;`+decl+`}`+
			`</style></head><body><div></div></body></html>`, 0)
	}
	emSize, pxSize := bgEm(`background-size:5em`), bgEm(`background-size:100px`)
	emPos, pxPos := bgEm(`background-position:1em 0`), bgEm(`background-position:20px 0`)
	check("an em in background-size and background-position is the element's",
		fmt.Sprint(displaylist.DlTileTw(emSize, 0) == displaylist.DlTileTw(pxSize, 0),
			displaylist.DlTileOx(emPos, 0) == displaylist.DlTileOx(pxPos, 0)), "true true")
	// AND `opacity` IS A GROUP (D918): no host read it, so a half-transparent
	// box painted opaque. Its steps are bracketed by a group at its alpha now --
	// ONE group around everything it holds, not an alpha on each command, which
	// is css-color-4 §3.2's `rendered into an offscreen image` and the
	// difference wherever two of its parts overlap.
	opsOf := func(tape *port.Cells) string {
		var b strings.Builder
		for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
			op := displaylist.DlOp(tape, at)
			fmt.Fprint(&b, op)
			if op == displaylist.DlGroup() {
				fmt.Fprintf(&b, "@%d", displaylist.DlGroupAlpha(tape, at))
			}
			b.WriteString(" ")
		}
		return strings.TrimSpace(b.String())
	}
	opDoc := func(body string) *port.Cells {
		return dlImg(`<html><head><style>body{margin:0;display:contents}</style></head><body>`+
			body+`</body></html>`, 0)
	}
	check("a box with opacity is a group at its alpha",
		opsOf(opDoc(`<div style="opacity:0.5;background-color:#ff0000;width:10px;height:10px"></div>`)),
		"7@128 1 8")
	check("and one at opacity 1 is none",
		opsOf(opDoc(`<div style="opacity:1;background-color:#ff0000;width:10px;height:10px"></div>`)),
		"1")
	// AND OPACITY MAKES A STACKING CONTEXT, which is what keeps the group whole:
	// A holds a `z-index: 1` child and is followed by an in-flow B. A is painted
	// as a unit after B, the child inside it -- where without the trigger the
	// child would belong to the root's context and B's fill would land inside
	// A's group.
	check("a translucent box is a stacking context its group holds whole",
		opsOf(opDoc(`<div style="opacity:0.5;background-color:#ff0000;height:10px">`+
			`<div style="position:relative;z-index:1;background-color:#0000ff;height:5px"></div></div>`+
			`<div style="background-color:#00ff00;height:10px"></div>`)),
		"1 7@128 1 1 8")
	check("and what it holds is inside the one group",
		opsOf(opDoc(`<div style="opacity:50%"><div style="background-color:#ff0000;height:10px"></div>`+
			`<div style="background-color:#0000ff;height:10px;margin-top:-5px"></div></div>`)),
		"7@128 1 1 8")
	// AND A BACKGROUND COLOUR AND A BACKGROUND IMAGE ARE TWO COMMANDS, the colour
	// UNDER the image -- Appendix E's step 2 before its step 3.
	// AND THE AREAS ARE THE FRAGMENT'S (D925): until then the host sized them
	// from the SPECIFIED `width`, so an auto-width block's background image
	// was painted in an area of nothing. A 40px picture at `100%` lands its own
	// width back from the far edge of the box the page made, and
	// `background-clip` and `background-origin` step both areas in.
	areaDoc := func(css string) *port.Cells {
		return dlImg(`<html><head><style>body{margin:0;display:contents}`+
			`div{height:40px;background-image:url(p.png);background-repeat:no-repeat;`+
			css+`}</style></head><body><div></div></body></html>`, 0)
	}
	autoTape := areaDoc(`background-position:100% 0`)
	check("an auto-width box's image is painted across the box",
		fmt.Sprint(displaylist.DlTileW(autoTape, 0), displaylist.DlTileOx(autoTape, 0)),
		"25600 23040")
	// AND THE WHOLE `<position>` GRAMMAR (D928): one value names one axis and
	// centres the other -- `right` was bottom right, the value read for both --
	// two keywords come in either order, and three or four pair a keyword with
	// an offset INWARD from it. A 40 by 20 picture in a 400 by 40 area.
	posOf := func(v string) string {
		t := areaDoc(`background-position:` + v)
		return fmt.Sprint(displaylist.DlTileOx(t, 0), displaylist.DlTileOy(t, 0))
	}
	check("a one-value position is that axis, the other centred",
		posOf(`right`), "23040 640")
	check("and two keywords in either order",
		posOf(`top center`), "11520 0")
	check("and four values are offsets inward from their edges",
		posOf(`right 10px bottom 5px`), "22400 960")
	check("and three values leave the bare keyword at its edge",
		posOf(`left 10px top`), "640 0")
	// AND A LIST IS LAYERS, BACK TO FRONT (D930): until then only the first
	// image was read. The bottom layer -- the last listed -- is drawn first and
	// each layer takes its own item of every other list, a short list repeated.
	layered := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{height:40px;background-image:url(a.png),url(b.png);`+
		`background-repeat:no-repeat,repeat;background-position:right,left}`+
		`</style></head><body><div></div></body></html>`, 0)
	var tiles []string
	for at := int32(0); at < port.CellsLen(layered); at = displaylist.DlNext(layered, at) {
		if displaylist.DlOp(layered, at) == displaylist.DlTile() {
			tiles = append(tiles, fmt.Sprint(displaylist.DlTileSx(layered, at), "@",
				displaylist.DlTileOx(layered, at)))
		}
	}
	check("a list of background images is layers, the last listed drawn first",
		strings.Join(tiles, " "), "2560@0 0@23040")
	three := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{height:40px;background-image:url(a.png),url(b.png),url(c.png);`+
		`background-repeat:no-repeat,repeat}`+
		`</style></head><body><div></div></body></html>`, 0)
	var steps []string
	for at := int32(0); at < port.CellsLen(three); at = displaylist.DlNext(three, at) {
		if displaylist.DlOp(three, at) == displaylist.DlTile() {
			steps = append(steps, fmt.Sprint(displaylist.DlTileSx(three, at)))
		}
	}
	check("and a short list is repeated across the layers",
		strings.Join(steps, " "), "0 2560 0")
	clipTape := areaDoc(`border:5px solid #000;padding:10px;background-clip:content-box;` +
		`background-origin:content-box`)
	check("and background-clip and -origin step both areas in by the border and the padding",
		fmt.Sprint(displaylist.DlTileX(clipTape, 0), displaylist.DlTileOx(clipTape, 0),
			displaylist.DlTileW(clipTape, 0)), "960 960 23680")
	// D1164: CSS2.2 8.4 resolves all four percentages against the 400px
	// containing block, not the child's width or height. Backgrounds3 2.7/2.8.
	paddingArea := func(css string) string {
		t := areaDoc(css + `;background-origin:content-box;background-clip:content-box`)
		for at := int32(0); at < port.CellsLen(t); at = displaylist.DlNext(t, at) {
			if displaylist.DlOp(t, at) == displaylist.DlTile() {
				return fmt.Sprint(displaylist.DlTileX(t,at), " ",displaylist.DlTileY(t,at), " ",displaylist.DlTileW(t,at), " ",displaylist.DlTileH(t,at), " ",displaylist.DlTileOx(t,at), " ",displaylist.DlTileOy(t,at))
			}
		}
		return "no tile"
	}
	check("resolved-padding: percentage edges reach content origin and clip", paddingArea(`border:5px solid black;padding:10%`), "2880 2880 19840 2560 2880 2880")
	check("resolved-padding: asymmetric percentages use the containing width", paddingArea(`width:120px;border:5px solid black;padding:5% 10% 15% 20%`), "5440 1600 7680 2560 5440 1600")
	check("resolved-padding: calc retains its length and percentage", paddingArea(`width:120px;padding:calc(10% + 3px)`), "2752 2752 7680 2560 2752 2752")
	check("resolved-padding: RTL keeps physical edges", paddingArea(`width:120px;direction:rtl;padding:5% 10% 15% 20%`), "5120 1280 7680 2560 5120 1280")
	check("resolved-padding: percentage zero retains absolute borders", paddingArea(`width:120px;border:5px solid black;padding:0%`), "320 320 7680 2560 320 320")
	colourClip, _ := dl(`<html><head><style>body{margin:0;display:contents}`+
		`div{height:40px;border:5px solid #000;padding:10px;background:#00f;`+
		`background-clip:padding-box}</style></head><body><div></div></body></html>`, 0)
	check("and background-clip clips the colour too",
		fmt.Sprint(port.CellsAt(colourClip, displaylist.DlFillPathAt(colourClip, 0)+2)), "320")
	// AND A REPLACED ELEMENT'S CONTENT BOX IS ITS FRAGMENT'S (D926): a 40 by 20
	// picture given `height: 40px` is 80px wide by its ratio, which the host had
	// answered from the specified `width: auto` as the natural 40. And `cover`
	// in a square box hangs over two edges, so it is clipped to the box.
	imgOnly := func(css string) *port.Cells {
		return dlImg(`<html><head><style>body{margin:0;display:contents}`+
			`img{display:block;`+css+`}</style></head><body><img src="p.png"></body></html>`, 0)
	}
	// Inline replaced boxes get synthetic placements after block layout.
	paddingInline := func(value string) string {
		tape:=dlText(`<html><head><style>`+fontCSS+`html{font:16px A;line-height:20px}body{margin:0;display:contents}img{width:120px;height:40px;padding:`+value+`;background:blue;background-clip:content-box}</style></head><body>a<img></body></html>`,0)
        hasFill:=false
        for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at) { if displaylist.DlOp(tape,at)==displaylist.DlFill() {hasFill=true} }
        if !hasFill {return ""}
		var cells []string
		for k:=int32(0);k<port.CellsLen(tape);k++ { cells=append(cells,fmt.Sprint(port.CellsAt(tape,k))) }
		return strings.Join(cells," ")
	}
	check("resolved-padding: inline replaced placement retains resolved edges",fmt.Sprint(len(paddingInline("10%"))>20 && paddingInline("10%")==paddingInline("40px")),"true")
	// HTML 15.4.3 and 2.3.4.4: dimension hints use the author-origin hint
	// sheet; loaded natural dimensions remain the ratio for auto sizing.
	imageHint := func(attrs, css string) string {
		tape := dlImg(`<style>body{margin:0;display:contents}img{display:block}`+css+`</style><img src="p.png" `+attrs+`>`,0)
		for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at) { if displaylist.DlOp(tape,at)==displaylist.DlImage(){return fmt.Sprint(displaylist.DlImageW(tape,at)," ",displaylist.DlImageH(tape,at))} }
		return "none"
	}
	check("image hints: both HTML dimensions size the decoded image",imageHint(`width="80" height="40"`,``),"5120 2560")
	check("image hints: width alone retains the natural ratio",imageHint(`width="80"`,``),"5120 2560")
	check("image hints: height alone retains the natural ratio",imageHint(`height="40"`,``),"5120 2560")
	check("image hints: author auto overrides hints and keeps natural dimensions",imageHint(`width="80" height="40"`,`:where(img){width:auto;height:auto}`),"2560 1280")
	check("image hints: auto height prefers the decoded ratio over attribute ratio",imageHint(`width="80" height="80"`,`img{height:auto}`),"5120 2560")
	check("image hints: dimension parsing preserves decimals and ignores trailing junk",imageHint(`width=" 80.5px" height="40.5"`,``),"5152 2592")
	check("image hints: percentages remain percentages",imageHint(`width="50%" height="30"`,``),"12800 1920")
	check("image hints: invalid signed dimensions leave natural dimensions",imageHint(`width="+80" height="-40"`,``),"2560 1280")
	{
		g:=nomeapi.New(nomeapi.NewConfig())
		d:=g.Expand(`<img id=t width="80" height="40">`)
		check("image hints: dimension pairs map to auto aspect ratio",d.Value(byID(d,"t"),"aspect-ratio"),"auto 80 / 40")
		d=g.Expand(`<img id=t width="50%" height="40">`)
		check("image hints: percent dimensions do not supply an aspect ratio",d.Value(byID(d,"t"),"aspect-ratio"),"auto")
	}
	tallImg := imgOnly(`height:40px`)
	check("an image given a height is its used width",
		fmt.Sprint(displaylist.DlImageW(tallImg, 0), displaylist.DlImageH(tallImg, 0)), "5120 2560")
	plain := imgOnly(``)
	check("and a block image with no size is its natural size, laid out as one",
		fmt.Sprint(displaylist.DlImageW(plain, 0), displaylist.DlImageH(plain, 0)), "2560 1280")
	// AND AN INLINE IMAGE IS DRAWN ON ITS LINE (D927): it wrote no command at
	// all, because block layout never sees an inline box. Its object character
	// is its own width now, its line metrics its margin box, and it is placed
	// where the line put it -- here after two 40px... characters of text.
	inlineDoc := func(body string) *port.Cells {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/n/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			if strings.HasSuffix(u, ".ttf") {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			}
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(40, 20)}
		})
		g := nomeapi.New(cfg)
		doc := g.Expand(`<html><head><style>@font-face{font-family:A;src:url(a.ttf)}` +
			`body{margin:0;display:contents}p{margin:0;font:16px A;line-height:20px}` +
			`</style></head><body>` + body + `</body></html>`)
		doc.Resolve(g)
		pr := g.Project(doc, nomeapi.Medium{Inline: 25600, FirstRoom: 25600,
			NextRoom: 25600, Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()})
		tape := port.NewCells()
		pr.DisplayList(g, doc, 0, tape)
		return tape
	}
	inl := inlineDoc(`<p><img src="p.png"></p>`)
	inlAt := int32(-1)
	for at := int32(0); at < port.CellsLen(inl); at = displaylist.DlNext(inl, at) {
		if displaylist.DlOp(inl, at) == displaylist.DlImage() {
			inlAt = at
		}
	}
	inlDesc := "none"
	if inlAt >= 0 {
		inlDesc = fmt.Sprint(displaylist.DlImageX(inl, inlAt), displaylist.DlImageY(inl, inlAt),
			displaylist.DlImageW(inl, inlAt), displaylist.DlImageH(inl, inlAt))
	}
	check("an inline image is drawn on its line at its own size", inlDesc, "0 0 2560 1280")
	// AND AFTER TEXT IT IS PAST THE TEXT'S ADVANCE, with the glyphs still drawn
	// and their pen moved by the image's width, not by `.notdef`'s.
	after := inlineDoc(`<p>ab<img src="p.png">c</p>`)
	var imgX, glyphRuns int32 = -1, 0
	var lastGlyphX int32 = -1
	for at := int32(0); at < port.CellsLen(after); at = displaylist.DlNext(after, at) {
		switch displaylist.DlOp(after, at) {
		case displaylist.DlImage():
			imgX = displaylist.DlImageX(after, at)
		case displaylist.DlGlyphs():
			glyphRuns++
			if n := displaylist.DlGlyphCount(after, at); n > 0 {
				lastGlyphX = displaylist.DlGlyphX(after, at, n-1)
			}
		}
	}
	check("and after text it is past the text, with the text after it past the image",
		fmt.Sprint(imgX > 0, glyphRuns > 0, lastGlyphX >= imgX+2560), "true true true")
	objPos := imgOnly(`width:80px;height:40px;object-fit:none;object-position:right 5px bottom 10px`)
	check("and object-position reads the same grammar",
		fmt.Sprint(displaylist.DlImageX(objPos, 0), displaylist.DlImageY(objPos, 0)), "2240 640")
	cover := imgOnly(`width:40px;height:40px;object-fit:cover`)
	check("and cover in a square box is clipped to it",
		fmt.Sprint(displaylist.DlOp(cover, 0) == displaylist.DlClipPush(), displaylist.DlCount(cover)),
		"true 3")
	tapeBoth3 := dlImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:80px;height:40px;background-color:#ff0000;`+
		`background-image:url(p.png)}`+
		`</style></head><body><div></div></body></html>`, 0)
	check("and a background colour comes under a background image",
		fmt.Sprint(displaylist.DlCount(tapeBoth3))+" "+
			fmt.Sprint(displaylist.DlOp(tapeBoth3, 0))+" "+
			fmt.Sprint(displaylist.DlOp(tapeBoth3,
				displaylist.DlNext(tapeBoth3, 0))), "2 1 6")

	// AND THE BYTES, which is SPEC 8's `emit(projection) -> bytes` and the end of
	// the pipeline: a string of HTML in and a PDF out. Every stage runs.
	render := func(html string) []byte {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/e/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(40, 20)}
		})
		g := nomeapi.New(cfg)
		return readable(g.Render(html, nomeapi.Medium{
			Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		}))
	}
	pdf := render(`<html><head><style>body{margin:0;display:contents}` +
		`p{height:100px;width:200px;margin:0;background-color:#ff0000}` +
		`</style></head><body><p></p></body></html>`)
	// §7.5.2: `the first line of a PDF file shall be a header consisting of the 5
	// characters %PDF- followed by a version number`, and then four high bytes so
	// that a transfer application treats the file as binary.
	check("a document renders to a PDF",
		fmt.Sprint(bytes.HasPrefix(pdf, []byte("%PDF-1.7\n%"))), "true")
	// §7.5.5: `the last line of the file shall contain only the end-of-file
	// marker, %%EOF`.
	check("and it ends with the end-of-file marker",
		fmt.Sprint(bytes.HasSuffix(pdf, []byte("%%EOF\n"))), "true")
	// AND THE FOUR OBJECTS ARE THERE, which is what a reader walks: a catalog, a
	// page tree, a page and a content stream.
	for _, want := range []string{"/Type /Catalog", "/Type /Pages",
		"/Type /Page ", "/Contents ", "/MediaBox", "startxref"} {
		check("and it carries "+want,
			fmt.Sprint(bytes.Contains(pdf, []byte(want))), "true")
	}
	// AND THE BACKGROUND IS IN THE CONTENT STREAM, as `rg` and a subpath and `f`
	// -- which is the row that says the whole pipeline ran rather than that a
	// skeleton was written. Red at 255 over 256 is `0.99609375`.
	check("and the background is a fill in the content stream",
		fmt.Sprint(bytes.Contains(pdf, []byte("0.99609375 0 0 rg"))), "true")
	check("and the fill is painted",
		fmt.Sprint(bytes.Contains(pdf, []byte("\nf\n"))), "true")
	// AND THE MEDIA BOX IS THE MEDIUM'S, in PDF units: 40800 layout units is 478.125
	// and 52800 is 618.75.
	check("and the media box is the medium's page",
		fmt.Sprint(bytes.Contains(pdf,
			[]byte("/MediaBox [0 0 478.125 618.75]"))), "true")
	// AND `@page` MAKES THE PAGE (D959): its `size` is the media box and its
	// margins put the page area inside it -- the vertical half by the flip and
	// the horizontal half by a `cm`. P5.16's slides are the first case: a
	// 16:9 page, one slide a page, and 1280px is 960pt.
	paged := func(page, body string) string {
		return string(render(`<html><head><style>` + page +
			`body{margin:0;display:contents}` +
			`p{width:200px;margin:0;background-color:#ff0000}` +
			`</style></head><body>` + body + `</body></html>`))
	}
	slides := paged(`@page{size:1280px 720px;margin:0}`+
		`section{height:720px;break-after:page}`,
		`<section><p style="height:10px">1</p></section>`+
			`<section><p style="height:10px">2</p></section>`+
			`<section><p style="height:10px">3</p></section>`)
	check("a 16:9 @page is a 16:9 media box",
		fmt.Sprint(strings.Count(slides, "/MediaBox [0 0 960 540]")), "3")
	check("and one slide is one page",
		fmt.Sprint(strings.Count(slides, "/Type /Page ")), "3")
	// A DESCRIPTOR WRITTEN AFTER `size` IS NOT `size`: `marks` has no property
	// row either, and the cascade's descriptor bucket would hand it the win.
	check("and a later descriptor does not displace size",
		fmt.Sprint(strings.Contains(paged(`@page{size:1280px 720px;marks:crop}`,
			`<p style="height:10px">a</p>`), "/MediaBox [0 0 960 540]")), "true")
	mediaBox := regexp.MustCompile(`/MediaBox \[[^\]]*\]`)
	// 210mm by 148mm, each rounded to a 64th of a pixel first: 595.2756pt
	// and 419.5276pt to the millimetre, and these to the LayoutUnit.
	check("a named size is its size, turned by landscape",
		mediaBox.FindString(paged(`@page{size:A5 landscape}`,
			`<p style="height:10px">a</p>`)), "/MediaBox [0 0 595.27734375 419.53125]")
	// THE MARGINS: 30px left is a 22.5pt move, and the 20px top puts the
	// area's top edge at 300px - 20px = 280px from the bottom, which is 210pt.
	margins := paged(`@page{size:400px 300px;margin:20px 30px}`,
		`<p style="height:100px">a</p>`)
	check("a left margin moves the page's content",
		fmt.Sprint(strings.Contains(margins, "\n1 0 0 1 22.5 0 cm\n")), "true")
	check("and a top margin moves it down",
		fmt.Sprint(strings.Contains(margins, " 210 ")), "true")
	check("and the media box is the page box, margins and all",
		fmt.Sprint(strings.Contains(margins, "/MediaBox [0 0 300 225]")), "true")
	// AN ORIENTATION ALONE TURNS THE MEDIUM, and auto margins are nought.
	check("size: landscape turns a portrait medium",
		mediaBox.FindString(paged(`@page{size:landscape}`, `<p style="height:10px">a</p>`)),
		"/MediaBox [0 0 618.75 478.125]")
	autoMargins := paged(`@page{size:400px 300px;margin:auto}`, `<p style="height:10px">a</p>`)
	check("and an auto page margin is nought",
		fmt.Sprintln(strings.Contains(autoMargins, " cm\n"), mediaBox.FindString(autoMargins)),
		"false /MediaBox [0 0 300 225]\n")
	check("and no margin is no move",
		fmt.Sprint(strings.Contains(slides, " cm\n")), "false")
	// A PERCENTAGE IS OF ITS OWN AXIS (css-page-3 §3): 10% left of a 400px
	// width is 40px = 30pt, and 10% top of a 200px height is 20px.
	pct := paged(`@page{size:400px 200px;margin-left:10%;margin-top:10%}`,
		`<p style="height:100px">a</p>`)
	check("a horizontal margin's percentage is of the width",
		fmt.Sprint(strings.Contains(pct, "\n1 0 0 1 30 0 cm\n")), "true")
	check("and a vertical one's of the height",
		fmt.Sprint(strings.Contains(pct, " 135 ")), "true")
	// AND THE AREA IS WHAT IS PAGINATED: two 150px blocks share a 300px page,
	// and `:first`'s 100px top margin leaves the first page 200px of room.
	firstPages := func(page string) string {
		return fmt.Sprint(strings.Count(paged(page,
			`<p style="height:150px"></p><p style="height:150px"></p>`),
			"/Type /Page "))
	}
	check("two blocks that fit a page's area share it",
		firstPages(`@page{size:400px 300px;margin:0}`), "1")
	check("and a :first margin takes the first page's room",
		firstPages(`@page{size:400px 300px;margin:0}@page :first{margin-top:100px}`), "2")
	// AND THE AREA'S WIDTH IS THE INLINE SIZE: an auto-width block in a 400px
	// page with 30px side margins is 340px = 255pt wide.
	wideFill := regexp.MustCompile(`([0-9.]+) [0-9.]+ m\n([0-9.]+) [0-9.]+ l`).FindStringSubmatch(
		paged(`@page{size:400px 300px;margin:20px 30px}`, `<p style="width:auto;height:10px"></p>`))
	got := "no fill"
	if wideFill != nil {
		a, _ := strconv.ParseFloat(wideFill[1], 64)
		b, _ := strconv.ParseFloat(wideFill[2], 64)
		got = fmt.Sprint(b - a)
	}
	check("and an auto width fills the page area", got, "255")
	check("and a bottom margin takes room too",
		firstPages(`@page{size:400px 300px;margin:0 0 100px}`), "2")
	// AND THE ROOM AFTER THE FIRST PAGE IS A LEFT PAGE'S: four 150px blocks
	// are two pages of 300px, and three when page two has only 200px.
	check("and the second page's room is a left page's",
		fmt.Sprint(strings.Count(paged(`@page{size:400px 300px;margin:0}@page :left{margin-top:100px}`,
			`<p style="height:150px"></p><p style="height:150px"></p>`+
				`<p style="height:150px"></p><p style="height:150px"></p>`), "/Type /Page ")), "3")
	// AND A LEFT PAGE IS THE SECOND: the first page is a right page in a
	// left-to-right progression (§3.3), so `:left`'s margin moves page two only.
	sides := paged(`@page{size:400px 300px;margin:0}@page :left{margin-left:40px}`,
		`<p style="height:250px"></p><p style="height:250px"></p>`)
	check("a :left margin moves the second page and not the first",
		fmt.Sprint(strings.Count(sides, "\n1 0 0 1 30 0 cm\n")), "1")
	// AND AN OPACITY GROUP IS A TRANSPARENCY GROUP FORM (D919): the page paints
	// the form at the group's alpha, and the form holds the group's commands
	// composited on their own -- css-color-4 §3.2's offscreen image, which an
	// alpha on each command is not wherever two of them overlap.
	groupPDF := render(`<html><head><style>body{margin:0;display:contents}` +
		`</style></head><body><div style="opacity:0.5;background-color:#ff0000;` +
		`width:10px;height:10px"></div></body></html>`)
	for _, want := range []string{"/Subtype /Form", "/Group << /S /Transparency >>",
		"/A128 gs\n/Fm0 Do\nQ\n", "/A128 << /ca 0.5 >>", "/XObject << /Fm0 ",
		"0.99609375 0 0 rg"} {
		check("and an opacity group's PDF carries "+want,
			fmt.Sprint(bytes.Contains(groupPDF, []byte(want))), "true")
	}
	check("and a document without one has no form",
		fmt.Sprint(bytes.Contains(pdf, []byte("/Fm0"))), "false")
	// AND A DOCUMENT OF THREE PAGES IS THREE PAGES IN THE FILE, which is the row
	// that says the loop over pages is a loop.
	manyPages := render(`<html><head><style>body{margin:0;display:contents}` +
		`p{height:700px;width:200px;margin:0;background-color:#00ff00}` +
		`</style></head><body><p></p><p></p><p></p></body></html>`)
	check("and three pages are three page objects",
		fmt.Sprint(bytes.Count(manyPages, []byte("/Type /Page "))), "3")
	check("and the page tree counts them",
		fmt.Sprint(bytes.Contains(manyPages, []byte("/Count 3"))), "true")
	// AND AN AUTHOR'S PAGE BREAK IS A PAGE BREAK (D887): the `brk` arena went in
	// empty, so `break-before: page` -- and the legacy `page-break-before:
	// always` every print stylesheet writes -- had never broken a page.
	pagesOf := func(second string) string {
		return fmt.Sprint(bytes.Count(render(`<html><head><style>body{margin:0;display:contents}`+
			`p{height:100px;width:200px;margin:0;background-color:#00ff00}`+
			`</style></head><body><p>a</p><p style="`+second+`">b</p></body></html>`),
			[]byte("/Type /Page ")))
	}
	check("two short blocks share a page",
		pagesOf(""), "1")
	check("and break-before: page puts the second on a page of its own",
		pagesOf("break-before:page"), "2")
	check("and so does the legacy page-break-before: always",
		pagesOf("page-break-before:always"), "2")
	// AND A FORCED BREAK INSIDE `body` BREAKS THE PAGE (D952): a parent laid
	// a child that fitted out with no room, so every forced break below the
	// root's own children was ignored -- which is every break in an HTML
	// document whose `body` is a block. Inside `body` and one level deeper.
	nested := func(wrap string) string {
		return fmt.Sprint(bytes.Count(render(`<html><head><style>p{height:100px;width:200px;margin:0}</style></head><body>`+
			wrap+`<p>a</p><p style="break-before:page">b</p>`+strings.Repeat("</div>", strings.Count(wrap, "<div"))+`</body></html>`),
			[]byte("/Type /Page ")))
	}
	check("a forced break inside body breaks the page", nested("")+" "+nested("<div>"), "2 2")
	// AND A FIRST CHILD'S FORCED BREAK IS ITS CONTAINER'S (D1068), css-break-3
	// §3.1.1 -- `h1 { break-before: page }` inside an `<article>` is how a
	// book's chapters are written, and no host had ever propagated it, so the
	// break sat between a box and its container where none is allowed and the
	// second article ran on. A last child's `break-after` the same. But a page
	// break STOPS BELOW THE ROOT: css-page-3 §3.3 answers one that reaches it
	// with a suppressed empty page (D722), which no host suppresses yet, so the
	// first article's would print a blank first page. It stops at the start of
	// the document, where no break is taken, as browsers do.
	propagated := func(body string) string {
		return fmt.Sprint(bytes.Count(render(`<html><head><style>p,h1{height:100px;width:200px;margin:0}</style></head><body>`+
			body+`</body></html>`), []byte("/Type /Page ")))
	}
	check("a first child's break-before breaks before its container",
		propagated(`<article><p>a</p></article><article><h1 style="break-before:page">b</h1><p>c</p></article>`), "2")
	check("and a last child's break-after after its container",
		propagated(`<article><p>a</p><p style="break-after:page">b</p></article><article><p>c</p></article>`), "2")
	check("and the first article's stops below the root and prints no empty page",
		propagated(`<article><h1 style="break-before:page">a</h1></article><article><p>b</p></article>`), "1")
	// NOT FROM A CHILD OUT OF FLOW (the 2017 change §3.1.1 names), and NOT
	// OUT OF A FLEX CONTAINER, which §3.1.1 leaves to its layout mode.
	check("an out-of-flow first child's break-before stays its own",
		propagated(`<p>a</p><div><p style="float:left;break-before:page">b</p><p>c</p></div>`), "1")
	// AND THE ROOT'S OWN `break-before` NO LONGER PANICS: §3.3's suppressed
	// page is a -1 in `pagefrags` (D722) and `rd-placements` read a fragment
	// at it -- unreachable while nothing propagated, reachable by an author
	// writing it on `html` all along.
	check("a root break-before renders",
		fmt.Sprint(bytes.HasPrefix(render(`<html style="break-before:page"><body><p>a</p></body></html>`),
			[]byte("%PDF-"))), "true")
	check("root break: suppresses the leading empty page",
		fmt.Sprint(bytes.Count(render(`<html style="break-before:page"><body><p>a</p></body></html>`), []byte("/Type /Page "))), "1")
	// D1124: css-break-3 3.1.1 permits breaks between siblings; css-page-3
	// 3.3 suppresses the empty prefix at the root and preserves its physical
	// side. :first, counters and destinations use printed page zero.
	rootGeometry := func(value string, dir int32) string {
		g := nomeapi.New(nomeapi.NewConfig())
		html := `<html style="break-before:` + value + `"><head><style>` +
			`@page{size:200px 200px;margin:0}` +
			`@page:first:left{size:300px 200px}` +
			`@page:first:right{size:400px 200px}` +
			`body,p{margin:0}p{height:20px}</style></head><body><p>a</p></body></html>`
		pdf := string(readable(g.Render(html, nomeapi.Medium{
			Inline: 40800, FirstRoom: 52800, NextRoom: 52800, Mode: wm.WmHorizontalTb(), Dir: dir})))
		return fmt.Sprint(strings.Count(pdf, "/Type /Page "), " ", mediaBox.FindString(pdf))
	}
	for _, tc := range []struct {
		value    string
		ltr, rtl string
	}{
		{"auto", "300", "225"}, {"page", "225", "300"},
		{"left", "225", "225"}, {"right", "300", "300"},
		{"recto", "300", "225"}, {"verso", "225", "300"},
	} {
		check("root break: first printed geometry ltr "+tc.value,
			rootGeometry(tc.value, wm.WmLtr()), "1 /MediaBox [0 0 "+tc.ltr+" 150]")
		check("root break: first printed geometry rtl "+tc.value,
			rootGeometry(tc.value, wm.WmRtl()), "1 /MediaBox [0 0 "+tc.rtl+" 150]")
	}
	check("root break: an interior spread blank remains printed",
		fmt.Sprint(bytes.Count(render(`<html style="break-before:left"><head><style>`+
			`p{height:20px;margin:0}body{margin:0}</style></head><body>`+
			`<p>a</p><p style="break-before:left">b</p></body></html>`), []byte("/Type /Page "))), "3")
	check("and a flex item's does not leave its container",
		propagated(`<p>a</p><div style="display:flex"><p style="break-before:page">b</p></div>`), "1")
	// AND THE LEGACY ONE IS A SHORTHAND OF THE MODERN (D937), css-break-3 §3.4,
	// so the later of the two declarations wins: the hosts read the legacy
	// property when `break-*` said `auto`, so a later `break-before: auto`
	// could not undo an earlier `page-break-before: always`.
	check("and a later break-before undoes an earlier page-break-before",
		pagesOf("page-break-before:always;break-before:auto"), "1")
	check("and a later page-break-before undoes an earlier break-before",
		pagesOf("break-before:page;page-break-before:auto"), "1")
	check("and break-after on the first does too",
		fmt.Sprint(bytes.Count(render(`<html><head><style>body{margin:0;display:contents}`+
			`p{height:100px;width:200px;margin:0;background-color:#00ff00}`+
			`</style></head><body><p style="break-after:page">a</p><p>b</p></body></html>`),
			[]byte("/Type /Page "))), "2")

	// AND TEXT REACHES THE PAGE, which needs a FONT: §9.7's five objects and a
	// `/Resources` entry naming the Type 0 one. `pf-embed` has written those five
	// since D5xx's P5.5 and nothing called it.
	renderRaw := func(html string) []byte {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/t/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		return g.Render(html, nomeapi.Medium{
			Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		})
	}
	// THE ROWS READ OPERATORS, and since D853 the streams that hold them are
	// compressed -- so every row below reads the file with its FlateDecode
	// streams inflated in place, and the rows about compression read it raw.
	renderText := func(html string) []byte { return readable(renderRaw(html)) }
	// D1117: the public profile setting requests a structure tree. HEAD's
	// invoice with PROFILE_UA=1 had no StructTreeRoot (26,155 bytes).
	{
		cfg := nomeapi.NewConfig()
		cfg.Setting("pdf-ua", "yes")
		cfg.BaseURL = "https://example.org/t/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		repeatedTagged := string(inflated(g.Render(repeatHTML, nomeapi.Medium{Inline: 25600, FirstRoom: 25600, NextRoom: 25600})))
		check("production tables: repeated groups retain one logical TH", fmt.Sprint(strings.Count(repeatedTagged, "/S /TH ")), "1")
		check("production tables: effective column span and header scope reach PDF", fmt.Sprint(strings.Contains(repeatedTagged, "/A << /O /Table /RowSpan 1 /ColSpan 2 /Scope /Column >>")), "true")
		check("production tables: later repeated text is marked as an artifact", fmt.Sprint(strings.Count(repeatedTagged, "/Artifact BMC") >= 6), "true")
		packedRaw := g.Render(`<html lang="en"><head><title>Tagged fixture</title><style>`+fontCSS+`</style></head><body><p>Pack this structure</p></body></html>`, nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800})
		check("tagged storage: compressed object stream", fmt.Sprint(bytes.Contains(packedRaw, []byte("/Type /ObjStm /N "))), "true")
		check("tagged storage: cross-reference stream", fmt.Sprint(bytes.Contains(packedRaw, []byte("/Type /XRef /W [1 4 4]"))), "true")
		tagged := string(inflated(g.Render(`<html lang="en"><head><title>Tagged fixture</title><style>`+fontCSS+
			`body{margin:0}p,h1{font:16px A;line-height:20px;color:#000} .ghost{display:none}</style></head><body>`+
			`<h1>Title</h1><p lang="es">uno <span>dos</span></p>`+
			`<p style="opacity:.5">group</p><p class="ghost">hidden</p>`+
			`</body></html>`, nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800})))
		for _, want := range []string{"/Type /StructTreeRoot", "/ParentTree ",
			"/MarkInfo << /Marked true >>", "/S /Document", "/S /H1", "/S /P",
			"/S /Span", "/StructParents 0", "/Lang <FEFF0065006E>",
			"/Lang <FEFF00650073>", "/Type /MCR", "/MCID 0", "BDC\n", "EMC\n", "/Stm "} {
			check("tagged PDF: "+want, fmt.Sprint(strings.Contains(tagged, want)), "true")
		}
		check("tagged PDF: marks surround line-level TJ arrays",
			fmt.Sprint(strings.Contains(tagged, "]TJ") && strings.Count(tagged, "BDC\n") == strings.Count(tagged, "EMC\n")), "true")
		g = nomeapi.New(cfg)
		artifact := string(inflated(g.Render(`<html lang="en"><head><title>Tagged fixture</title><style>`+fontCSS+
			`html{font:12px A;line-height:16px;color:#000}body{margin:0;display:contents}div,p{font:12px A;line-height:16px;color:#000}p{background:#eee;`+
			`border-bottom:1px solid red;text-decoration:underline}.hd{position:running(hd)}`+
			`@page{font:12px A;line-height:16px;color:#000;size:200px 160px;margin:24px;@top-left{content:element(hd)}`+
			`@bottom-center{content:"Page " counter(page)}}`+
			`</style></head><body><div class="hd">Running brand</div><p>Body text</p>`+
			`</body></html>`, nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800})))
		for _, want := range []string{"/Artifact BMC\n",
			"/Artifact << /Type /Pagination /Subtype /Header >> BDC\n",
			"/Artifact << /Type /Pagination /Subtype /Footer >> BDC\n"} {
			got := "true"
			if !strings.Contains(artifact, want) {
				got = fmt.Sprint(regexp.MustCompile(`/Artifact[^\n]*(?:BDC|BMC)`).FindAllString(artifact, -1))
			}
			check("tagged artifacts: "+want, got, "true")
		}
		check("tagged artifacts: every open mark closes",
			fmt.Sprint(strings.Count(artifact, "BDC\n")+strings.Count(artifact, "BMC\n") == strings.Count(artifact, "EMC\n")), "true")
		cfg = nomeapi.NewConfig()
		cfg.Setting("pdf-ua", "yes")
		cfg.BaseURL = "https://example.org/alt/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			if strings.HasSuffix(u, ".png") {
				return resources.Outcome{Kind: resources.Found, Bytes: tinyPNG(4, 2, 0)}
			}
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g = nomeapi.New(cfg)
		alternative := string(inflated(g.Render(`<html lang="en"><head><title>Tagged fixture</title><style>`+fontCSS+
			`html{font:16px A;line-height:20px;color:#000}body{margin:0}p{margin:0}`+
			`img{width:20px;height:10px}.gen::before{content:url(x.png)/"Generated café"}`+
			`.text::before{content:"visible"/"Spoken replacement"}`+
			`.counter{counter-reset:n 7}.counter::before{content:"v"/"Label " attr(data-name) " " counter(n)}`+
			`</style></head><body lang="fr"><p>office שלום 😀</p>`+
			`<img src="x.png" alt="Café"><img src="x.png" alt="ignored" aria-label="Readable">`+
			`<figure aria-label="The emblem"><img src="x.png" alt="Logo"></figure>`+
			`<img src="x.png" alt=""><p class="gen">body</p><p class="text">body</p>`+
			`<p class="counter" data-name="Alpha">body</p><x-language lang="de">Guten</x-language>`+
			`<dl><dt>Code</dt><dd>Value</dd><dt>Other</dt><dd>Definition</dd></dl>`+
			`</body></html>`, nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800})))
		for _, text := range []string{"Café", "Readable", "The emblem", "Logo", "Generated café", "Spoken replacement", "Label Alpha 7"} {
			check("tagged alternatives: "+text, fmt.Sprint(strings.Contains(alternative, "/Alt "+pdfWideText(text))), "true")
		}
		check("tagged alternatives: aria-label takes precedence over image alt",
			fmt.Sprint(strings.Contains(alternative, "/Alt "+pdfWideText("ignored"))), "false")
		check("tagged alternatives: logical bidi and non-BMP text is ActualText",
			fmt.Sprint(strings.Contains(alternative, "/ActualText "+pdfWideText("office שלום 😀"))), "true")
		for _, lang := range []string{"en", "fr", "de"} {
			check("tagged alternatives: language "+lang, fmt.Sprint(strings.Contains(alternative, "/Lang "+pdfWideText(lang))), "true")
		}
		check("tagged alternatives: decorative image paints as an artifact",
			fmt.Sprint(regexp.MustCompile(`(?s)/Artifact BMC.*?/Im[0-9]+ Do.*?EMC`).MatchString(alternative)), "true")
		g = nomeapi.New(cfg)
		linked := string(inflated(g.Render(`<html lang="en"><head><title>Tagged fixture</title><style>`+fontCSS+
			`html{font:16px A;line-height:20px;color:#000}body{margin:0}p{width:100px;margin:0}`+
			`@page{size:200px 160px;margin:24px}</style></head><body>`+
			`<p><a href="https://example.org/">one two three four five six seven eight nine ten eleven twelve</a></p>`+
			`<p><a href="#destination">Go to the next page</a></p>`+
			`<p id="destination" style="break-before:page">Destination</p>`+
			"<ul>\n <li>One</li>\n <li>Two<ul>\n <li>Nested</li>\n </ul></li>\n</ul>"+
			"<dl>\n <dt>A</dt>\n <dt>B</dt>\n <dd>One</dd>\n <dd>Two</dd>\n <dt>C</dt>\n <dd>Three</dd>\n</dl></body></html>",
			nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800})))
		objects := map[string]string{}
		for _, m := range regexp.MustCompile(`(?s)(\d+) 0 obj\n(.*?)\nendobj`).FindAllStringSubmatch(linked, -1) {
			objects[m[1]] = m[2]
		}
		objrs := regexp.MustCompile(`/Type /OBJR /Obj (\d+) 0 R /Pg (\d+) 0 R`).FindAllStringSubmatch(linked, -1)
		annotations := strings.Count(linked, "/Subtype /Link ")
		parents := regexp.MustCompile(`/StructParent \d+`).FindAllString(linked, -1)
		check("tagged links: a wrapped link has multiple annotation rectangles", fmt.Sprint(annotations > 3), "true")
		check("tagged links: every annotation has one OBJR", fmt.Sprint(len(objrs)), fmt.Sprint(annotations))
		check("tagged links: every annotation has a StructParent", fmt.Sprint(len(parents)), fmt.Sprint(annotations))
		targets, pages := true, true
		for _, m := range objrs {
			targets = targets && strings.Contains(objects[m[1]], "/Subtype /Link ")
			pages = pages && strings.Contains(objects[m[2]], "/Type /Page ")
		}
		check("tagged links: OBJRs reference actual link annotation objects", fmt.Sprint(targets && len(objrs) > 0), "true")
		check("tagged links: each OBJR names its source page", fmt.Sprint(pages && len(objrs) > 0), "true")
		check("tagged links: URI and internal anchors both have Link structure", fmt.Sprint(strings.Count(linked, "/S /Link ")), "2")
		listChildren, listCount := true, 0
		for _, o := range objects {
			allowed := []string{}
			if strings.Contains(o, "/S /L ") {
				allowed = []string{"/S /LI ", "/S /Caption "}
				listCount++
			}
			if strings.Contains(o, "/S /LI ") {
				allowed = []string{"/S /Lbl ", "/S /LBody "}
			}
			if len(allowed) == 0 {
				continue
			}
			k := regexp.MustCompile(`/K \[([^]]*)\]`).FindStringSubmatch(o)
			if len(k) == 0 {
				listChildren = false
				continue
			}
			for _, c := range regexp.MustCompile(`(\d+) 0 R`).FindAllStringSubmatch(k[1], -1) {
				valid := false
				for _, role := range allowed {
					valid = valid || strings.Contains(objects[c[1]], role)
				}
				listChildren = listChildren && valid
			}
		}
		check("tagged lists: formatting whitespace is not a list child, including nested and multi-term lists", fmt.Sprint(listChildren && listCount == 3), "true")
		cfg.Setting("conformance", "PDF/A-2a")
		g = nomeapi.New(cfg)
		profileRaw := g.Render(`<html lang="en"><head><title>Archive</title><style>`+fontCSS+`</style></head><body><p>Archive</p></body></html>`, nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800})
		check("profile writer: metadata packet", fmt.Sprint(bytes.Contains(profileRaw, []byte("/Type /Metadata"))), "true")
		check("profile writer: output intent", fmt.Sprint(bytes.Contains(profileRaw, []byte("/Type /OutputIntent"))), "true")
		cfg.Setting("conformance", "none")
		port.InstallSetting(1, 0, false)
		port.InstallSetting(2, 0, false)
		// Restore this process's port before the following untagged engine rows.
		port.InstallSetting(3, 0, false)
	}

	// D1122: profile claims now have writer obligations, not just tags.
	{
		renderProfile := func(src, profile string, ua bool) (raw []byte, refusal string) {
			defer func() {
				if r := recover(); r != nil {
					refusal = fmt.Sprint(r)
				}
			}()
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome { return resources.Outcome{Kind: resources.Found, Bytes: realFont} })
			cfg.Setting("conformance", profile)
			if ua {
				cfg.Setting("pdf-ua", "yes")
			}
			raw = nomeapi.New(cfg).Render(src, nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800})
			return
		}
		source := `<html lang="en"><head><title>A &amp; B &lt;שלום&gt; 📘</title><meta name="author" content="Ana &amp; Ben">` +
			`<meta name="dcterms.created" content="2024-02-29T23:59:58Z"><meta name="dcterms.modified" content="2026-10-20T12:34:56Z">` +
			`<style>` + fontCSS + `</style></head><body><p>Archive text</p><p><a href="https://example.org/">Link</a></p></body></html>`
		for _, profile := range []string{"none", "PDF/A-2b", "PDF/A-2u", "PDF/A-2a", "PDF/A-3b", "PDF/A-3u", "PDF/A-3a"} {
			raw, refusal := renderProfile(source, profile, profile == "none")
			text := string(inflated(raw))
			check("profile writer: "+profile+" accepted", fmt.Sprint(refusal == "" && len(raw) > 0), "true")
			check("profile writer: "+profile+" escaped Dublin Core", fmt.Sprint(strings.Contains(text, `A &#38; B &#60;&#1513;&#1500;&#1493;&#1501;&#62; &#128216;`) && strings.Contains(text, `Ana &#38; Ben`)), "true")
			check("profile writer: "+profile+" authored XMP dates", fmt.Sprint(strings.Contains(text, `<xmp:CreateDate>2024-02-29T23:59:58Z</xmp:CreateDate>`) && strings.Contains(text, `<xmp:ModifyDate>2026-10-20T12:34:56Z</xmp:ModifyDate>`)), "true")
			check("profile writer: "+profile+" Info agrees", fmt.Sprint(strings.Contains(text, `/Title `+pdfWideText("A & B <שלום> 📘")) && strings.Contains(text, `/Author `+pdfWideText("Ana & Ben")) && strings.Contains(text, `/CreationDate `+pdfWideText("D:20240229235958Z"))), "true")
			if profile != "none" {
				check("profile writer: "+profile+" output intent", fmt.Sprint(strings.Contains(text, `/S /GTS_PDFA1`) && strings.Contains(text, `acsp`)), "true")
			}
		}
		a, why := renderProfile(source, "PDF/A-2a", true)
		b, _ := renderProfile(source, "PDF/A-2a", true)
		check("profile writer: combined claim is deterministic", fmt.Sprint(why == "" && bytes.Equal(a, b) && bytes.Contains(a, []byte(`<pdfuaid:part>1</pdfuaid:part>`)) && bytes.Contains(a, []byte(`<pdfaid:part>2</pdfaid:part>`))), "true")
		plain := `<html lang="en"><head><title>Profile</title><style>` + fontCSS + `</style></head><body><p>Body</p></body></html>`
		for _, c := range []struct {
			label, src, profile, want string
			ua                        bool
		}{
			{"language", strings.Replace(plain, `lang="en"`, "", 1), "PDF/A-2a", "document language", false},
			{"title", strings.Replace(plain, `<title>Profile</title>`, "", 1), "none", "document title", true},
			{"alternative", strings.Replace(plain, `<p>Body</p>`, `<figure><p>Caption</p></figure>`, 1), "none", "alternative text", true},
			{"CIDSet", plain, "PDF/A-1b", "CIDSet inventory", false},
			{"transparency", strings.Replace(plain, `<p>`, `<p style="opacity:.5">`, 1), "PDF/A-1b", "forbids transparency", false},
			{"date", strings.Replace(plain, `<title>`, `<meta name="dcterms.created" content="2023-02-29T00:00:00Z"><title>`, 1), "PDF/A-2b", "metadata date", false},
		} {
			_, refusal := renderProfile(c.src, c.profile, c.ua)
			check("profile refusal: "+c.label, fmt.Sprint(strings.Contains(refusal, c.want)), "true")
		}
		for _, kind := range []int32{1, 2, 3} {
			port.InstallSetting(kind, 0, false)
		}
	}

	textPDF := renderText(`<html><head><style>` + fontCSS +
		`body{margin:0;display:contents}` +
		`p{font:16px A;line-height:20px;width:400px;margin:0;color:#000000}` +
		`</style></head><body><p>hello</p></body></html>`)
	check("a document of text renders to a PDF",
		fmt.Sprint(bytes.HasPrefix(textPDF, []byte("%PDF-1.7\n%"))), "true")
	// §9.4's text object, and §9.7.4.2's `Identity-H` means the string IS the
	// glyph ids -- so a string is hexadecimal and not a literal one. SINCE D1099
	// a run is SEGMENTS, each a `Tm` and a `TJ` array whose strings the `/W`
	// widths advance (`pd-text`); the rows after this one read the file through
	// `readable`, which writes each glyph back out as the `Tm` and `Tj` it had.
	textOps := inflated(renderRaw(`<html><head><style>` + fontCSS +
		`body{margin:0;display:contents}` +
		`p{font:16px A;line-height:20px;width:400px;margin:0;color:#000000}` +
		`</style></head><body><p>hello</p></body></html>`))
	for _, want := range []string{"BT\n", "\nET\n", " Tf\n", " Tm[<", "]TJ\n"} {
		check("and its content stream carries "+strings.TrimSpace(want),
			fmt.Sprint(bytes.Contains(textOps, []byte(want))), "true")
	}
	// AND `hello` IS ONE SEGMENT: no glyph after `h` is on a quarter pixel, so
	// four glyphs follow the first by their widths, five ids in one array.
	check("and five glyphs on one baseline are one segment",
		fmt.Sprint(bytes.Count(textOps, []byte("]TJ\n")), " ",
			bytes.Count(textOps, []byte(" Tj\n"))), "1 0")
	check("whose strings are the five ids",
		regexp.MustCompile(`<[0-9A-F]+>|-?[0-9.]+`).ReplaceAllStringFunc(
			string(regexp.MustCompile(`Tm\[([^\]]*)\]TJ`).FindSubmatch(textOps)[1]),
			func(s string) string {
				if s[0] == '<' {
					return s
				}
				return " "
			}), "<004B> <0048> <004F> <004F> <0052>")
	// AND THE FIVE FONT OBJECTS ARE THERE, which is what makes the text visible
	// rather than a reference to nothing.
	for _, want := range []string{"/Type /Font", "/Subtype /Type0",
		"/Subtype /CIDFontType2", "/Type /FontDescriptor", "/FontFile2",
		"/Encoding /Identity-H", "/CIDToGIDMap /Identity"} {
		check("and the font carries "+want,
			fmt.Sprint(bytes.Contains(textPDF, []byte(want))), "true")
	}
	// AND THE PAGE NAMES IT, which is the join: a `/Resources` dictionary with a
	// `/Font` sub-dictionary mapping `/F0` to the Type 0 object.
	check("and the page's resources name the font",
		fmt.Sprint(bytes.Contains(textPDF,
			[]byte("/Resources << /Font << /F0 "))), "true")
	// AND THE PAGE'S `/Contents` NAMES THE CONTENT STREAM AND NOT A FONT OBJECT,
	// which a surviving mutation asked for: the font's FIVE objects come before
	// the streams, so a `/Contents` counting from one would name the `FontFile2`.
	// With one page and one font the stream is object six.
	check("and its contents name the stream past the font's five objects",
		fmt.Sprint(bytes.Contains(textPDF, []byte("/Contents 6 0 R"))), "true")
	// AND WITH NO TEXT THE STREAM IS OBJECT ONE, which is the other half: the
	// same reference is a different number, so the row above is about the shift
	// rather than about the constant six.
	check("where a document with no text names object one",
		fmt.Sprint(bytes.Contains(pdf, []byte("/Contents 1 0 R"))), "true")
	// AND THE FONT PROGRAM IS A SUBSET, which it was not until D852: the whole
	// 406 KB face went into every PDF. `/Length1` is §9.9's `length in bytes of
	// the clear-text font program`, and the program is what `sb-subset` cut --
	// so it is SMALLER than the face, and the file with it.
	len1 := regexp.MustCompile(`/Length1 (\d+)`).FindSubmatch(textPDF)
	program := 0
	if len1 != nil {
		program, _ = strconv.Atoi(string(len1[1]))
	}
	check("and the embedded program is a subset of the face",
		fmt.Sprint(program > 0 && program < len(realFont)/8), "true")
	// AND THE STREAMS ARE COMPRESSED, which they were not until D853: §7.4.4's
	// FlateDecode over the content stream and the font program. THE FILE AS
	// WRITTEN, not the readable copy every other row reads.
	textRaw := renderRaw(`<html><head><style>` + fontCSS +
		`body{margin:0;display:contents}` +
		`p{font:16px A;line-height:20px;width:400px;margin:0;color:#000000}` +
		`</style></head><body><p>hello</p></body></html>`)
	check("and so is the file",
		fmt.Sprint(len(textRaw) < len(realFont)/8), "true")
	// THREE: the content stream, the font program and -- since D857 -- the
	// ToUnicode CMap, which is text and was the one stream left as it was.
	check("and its content stream, font program and CMap are compressed",
		fmt.Sprint(bytes.Count(textRaw, []byte("/Filter /FlateDecode"))), "3")
	check("so the CMap is not legible either",
		fmt.Sprint(bytes.Contains(textRaw, []byte("beginbfchar"))), "false")
	check("so no operator is legible in the file as written",
		fmt.Sprint(bytes.Contains(textRaw, []byte(" Tj\n"))), "false")
	check("and the file as written is smaller than the one it inflates to",
		fmt.Sprint(len(textRaw) < len(textPDF)), "true")
	// AND A READER CAN INFLATE THEM: `readable` is zlib's, not nome's, and it
	// leaves a stream it cannot inflate as it found it -- so a stream that SAYS
	// FlateDecode and is not would still say so here.
	check("and every compressed stream inflates",
		fmt.Sprint(bytes.Count(textPDF, []byte("/FlateDecode"))), "0")
	// AND `/Length1` IS THE PROGRAM'S CLEAR-TEXT LENGTH, Table 126's, and not
	// the compressed one -- which is the program stream's `/Length` once
	// inflated.
	font1 := regexp.MustCompile(`/Length (\d+) /Length1 (\d+)`).FindSubmatch(
		textPDF)
	check("and the program's Length1 is its clear-text length",
		fmt.Sprint(font1 != nil && string(font1[1]) == string(font1[2])),
		"true")
	check("and the file as written is well-formed",
		fmt.Sprint(bytes.HasPrefix(textRaw, []byte("%PDF-")) &&
			bytes.HasSuffix(textRaw, []byte("%%EOF\n"))), "true")
	// AND `/W` NAMES THE GLYPHS DRAWN, which until D852 it did not: `keep` is
	// the ids in the order the page met them -- h e l l o, 75 72 79 79 82 --
	// and it was handed to `pf-embed` AS THE FLAGS, so `/W` gave the widths of
	// glyphs 0 to 3. The flags are ids now: `.notdef` and the four letters, each
	// its own group because none is next to another, at the face's advances.
	check("and its widths are the glyphs drawn",
		fmt.Sprint(bytes.Contains(textPDF, []byte(
			"/W [ 0 [ 750 ] 72 [ 556 ] 75 [ 611 ] 79 [ 278 ] 82 [ 611 ] ]"))),
		"true")
	// AND A CFF FACE EMBEDS A BARE CFF, which until D852 it did not: `pd-file`
	// handed `pf-embed` the whole OpenType file as the program, and a descriptor
	// that says `FontFile3` with `/Subtype /CIDFontType0C` promises §9.9's
	// `compact font format` -- a `CFF ` table and nothing around it. A reader
	// finds `OTTO` where the CFF header belongs. It is `cf-subset`'s bytes now:
	// header major 1, and smaller than the table it was cut from.
	cffFace, cErr := os.ReadFile(filepath.Join(os.Args[1], "..", "cff",
		"SubsetLatinCFF.otf"))
	if cErr != nil {
		check("the CFF face is readable", cErr.Error(), "nil")
	}
	cffCfg := nomeapi.NewConfig()
	cffCfg.BaseURL = "https://example.org/c/"
	cffCfg.Resolver("https", func(u string) resources.Outcome {
		return resources.Outcome{Kind: resources.Found, Bytes: cffFace}
	})
	cffPDF := readable(nomeapi.New(cffCfg).Render(`<html><head><style>`+
		fontCSS+`body{margin:0;display:contents}`+
		`p{font:16px A;line-height:20px;width:400px;margin:0}`+
		`</style></head><body><p>hello</p></body></html>`, nomeapi.Medium{
		Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
		Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
	}))
	check("a CFF face's text is drawn",
		fmt.Sprint(bytes.Count(cffPDF, []byte(" Tj\n"))), "5")
	program3 := regexp.MustCompile(
		`/Subtype /CIDFontType0C /Length (\d+) >>\nstream\n`).FindSubmatchIndex(
		cffPDF)
	head, weight := "", 0
	if program3 != nil {
		weight, _ = strconv.Atoi(string(cffPDF[program3[2]:program3[3]]))
		head = fmt.Sprintf("% x", cffPDF[program3[1]:program3[1]+3])
	}
	check("and its program is a bare CFF, header first", head, "01 00 04")
	// THE TABLE'S OWN LENGTH, from the face's directory: a subset is smaller
	// than the `CFF ` table, where the bug embedded MORE than it.
	table := 0
	for i := 0; i < int(cffFace[4])<<8|int(cffFace[5]); i++ {
		rec := cffFace[12+16*i:]
		if string(rec[:4]) == "CFF " {
			table = int(rec[12])<<24 | int(rec[13])<<16 | int(rec[14])<<8 |
				int(rec[15])
		}
	}
	check("and a subset of the face's CFF table",
		fmt.Sprint(weight > 0 && weight < table), "true")
	check("and the CFF face's widths are the glyphs drawn",
		fmt.Sprint(bytes.Contains(cffPDF, []byte("/W [ 0 [ ")) &&
			bytes.Contains(cffPDF, []byte(" 70 [ ")) &&
			bytes.Contains(cffPDF, []byte(" 73 [ ")) &&
			bytes.Contains(cffPDF, []byte(" 77 [ ")) &&
			bytes.Contains(cffPDF, []byte(" 80 [ "))), "true")

	// AND TEXT WITH NO DECLARED COLOUR IS DRAWN, which until D851 it was not.
	// `color`'s INITIAL VALUE IS `canvastext` -- a css-color-4 SYSTEM COLOUR --
	// and `parse-color` knew no system colours, so the paragraph had no colour,
	// no text run, and the PDF no `Tj`. Every row above sets `color`; an
	// ordinary document does not.
	plainPDF := renderText(`<html><head><style>` + fontCSS +
		`body{margin:0;display:contents}` +
		`p{font:16px A;line-height:20px;width:400px;margin:0}` +
		`</style></head><body><p>hello</p></body></html>`)
	check("a paragraph with no declared colour is drawn",
		fmt.Sprint(bytes.Count(plainPDF, []byte(" Tj\n"))), "5")
	check("and in canvastext, which prints black",
		fmt.Sprint(bytes.Contains(plainPDF, []byte("\n0 0 0 rg\n"))), "true")
	// AND A SYSTEM COLOUR IS ITS OWN COLOUR AND NOT A FALLBACK TO BLACK, in the
	// case the author wrote it: `LinkText` is #0000ee, and 238/256 is exact.
	linkPDF := renderText(`<html><head><style>` + fontCSS +
		`body{margin:0;display:contents}` +
		`p{font:16px A;line-height:20px;width:400px;margin:0;color:LinkText}` +
		`</style></head><body><p>hello</p></body></html>`)
	check("and a declared LinkText is the link blue",
		fmt.Sprint(bytes.Contains(linkPDF, []byte("\n0 0 0.9296875 rg\n"))),
		"true")
	// AND A BORDER WITH NO DECLARED COLOUR PAINTS, which is the same gap one
	// step further: `border-color` is `currentcolor`, and that was `canvastext`.
	boxPDF := renderText(`<html><head><style>` + fontCSS +
		`body{margin:0;display:contents}` +
		`div{width:100px;height:50px;border:3px solid;color:Mark}` +
		`</style></head><body><div></div></body></html>`)
	check("and a border with no colour of its own paints its currentcolor",
		fmt.Sprint(bytes.Contains(boxPDF,
			[]byte("\n0.99609375 0.99609375 0 rg\n"))), "true")

	// AND THE TEXT COPIES, which until D847 it did not: the ToUnicode CMap was
	// written from an EMPTY pair list, so a reader selecting `hello` got nothing.
	// 9.10.3's `bfchar` maps a glyph to a character, and `hello` is four distinct
	// letters -- h, e, l, o -- so four entries.
	check("and the font maps its glyphs back to characters",
		fmt.Sprint(bytes.Contains(textPDF, []byte("4 beginbfchar"))), "true")
	// `<0068>` is `h`, which is the half of each pair a reader copies out.
	for _, ch := range []string{"<0068>", "<0065>", "<006C>", "<006F>"} {
		check("and the map names "+ch,
			fmt.Sprint(bytes.Contains(textPDF, []byte(ch))), "true")
	}
	// AND `l` IS NAMED ONCE, which is what a CMap is: `hello` has two of them and
	// one glyph, so a writer that appended every occurrence would say five.
	check("and a repeated letter is one entry",
		fmt.Sprint(bytes.Count(textPDF, []byte("<006C>"))), "1")
	// AND AN ELEMENT WITH `content-visibility: hidden` SKIPS ITS CONTENTS
	// (D858): css-contain-2 §4's `the element skips its contents`, which is how
	// a closed `<details>` hides what it holds. Its text is not drawn, and it is
	// sized AS IF EMPTY -- size containment -- so what follows it sits where it
	// would with nothing there at all.
	cvDoc := func(div string) []byte {
		return renderText(`<html><head><style>` + fontCSS +
			`body{margin:0;display:contents}` +
			`p{font:16px A;line-height:20px;width:400px;margin:0}` +
			`</style></head><body>` + div + `<p>b</p></body></html>`)
	}
	tmOf := func(pdf []byte) string {
		m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(pdf, -1)
		if len(m) == 0 {
			return ""
		}
		return string(m[len(m)-1][1])
	}
	cvHidden := cvDoc(`<div style="content-visibility:hidden"><p>hello</p></div>`)
	cvNone := cvDoc(``)
	cvShown := cvDoc(`<div><p>hello</p></div>`)
	check("an element that skips its contents draws none of them",
		fmt.Sprint(bytes.Count(cvHidden, []byte(" Tj\n"))), "1")
	check("and is sized as if empty, so what follows sits where it would alone",
		fmt.Sprint(tmOf(cvHidden) != "" && tmOf(cvHidden) == tmOf(cvNone) &&
			tmOf(cvShown) != tmOf(cvNone)), "true")
	// AND IT IS AN INDEPENDENT FORMATTING CONTEXT -- css-contain-2 §3.2's
	// layout containment -- so its top and bottom margins do NOT collapse
	// through it: CSS 2 §8.3.1 lets an empty box's margins meet only when it
	// establishes no block formatting context. 10 and 10 are twenty pixels,
	// where a plain empty `<div>` gives ten.
	yOf := func(div string) float64 {
		v, _ := strconv.ParseFloat(tmOf(cvDoc(div)), 64)
		return v
	}
	plainGap := yOf(``) - yOf(`<div style="margin:10px 0"></div>`)
	cvGap := yOf(``) - yOf(`<div style="margin:10px 0;content-visibility:hidden">`+
		`<p>hello</p></div>`)
	// THE SAME RULE FOR `display: flow-root`, which is where the fix is: until
	// D858 no host set `af-bfc`, so this collapsed through too.
	check("and neither do an empty flow root's",
		fmt.Sprint(yOf(``)-yOf(`<div style="margin:10px 0;display:flow-root"></div>`)),
		"15")
	check("and its margins do not collapse through it",
		fmt.Sprint(plainGap, cvGap), "7.5 15")
	// AND `auto` SKIPS NOTHING, which is SPEC §2.2's decision: a printed
	// document is relevant to its reader all at once.
	cvAuto := cvDoc(`<div style="content-visibility:auto"><p>hello</p></div>`)
	check("and content-visibility: auto draws everything",
		fmt.Sprint(bytes.Count(cvAuto, []byte(" Tj\n"))), "6")

	// AND A `<details>` IS HTML §15.5.5's SHADOW TREE (D859): its first
	// `summary` child in the first slot, everything else in a second whose
	// `content-visibility` is `hidden` until the element is `open`, and a
	// DEFAULT SUMMARY -- `Details` -- when it has no `<summary>`.
	dtDoc := func(body string) []byte {
		return renderText(`<html><head><style>` + fontCSS +
			`body{margin:0;display:contents}` +
			`details,p,summary{font:16px A;line-height:20px;width:400px;margin:0}` +
			`</style></head><body>` + body + `</body></html>`)
	}
	tjs := func(pdf []byte) int { return bytes.Count(pdf, []byte(" Tj\n")) }
	// AND A SHADOW TREE'S STYLES STAY IN IT, BOTH WAYS (D859), CSS Scoping 1
	// §3: until D859 no host told the cascade which tree a sheet was written
	// in, so a shadow `<style>` styled the whole document, a document rule
	// styled every shadow tree, and `:host` never matched -- which is what left
	// `<details>`' default summary a plain block.
	{
		g := nomeapi.New(nomeapi.NewConfig())
		colourIn := func(html, id string) string {
			dd := g.Expand(`<html><body>` + html + `</body></html>`)
			dd.Resolve(g)
			for _, el := range dd.Elements() {
				if dd.Attr(el, "id") == id {
					return dd.Value(el, "color")
				}
			}
			return "missing"
		}
		check("a shadow tree's sheet does not reach the document",
			colourIn(`<div><template shadowrootmode=open><style>p{color:red}</style>`+
				`<slot></slot></template></div><p id=t>x</p>`, "t"), "canvastext")
		check("and a document sheet does not reach into a shadow tree",
			colourIn(`<style>p{color:red}</style><div><template shadowrootmode=open>`+
				`<p id=t>x</p></template></div>`, "t"), "canvastext")
		check("but it still styles its own tree",
			colourIn(`<div><template shadowrootmode=open><style>p{color:red}</style>`+
				`<p id=t>x</p></template></div>`, "t"), "red")
		check("and :host is the element it hangs off",
			colourIn(`<div id=t><template shadowrootmode=open><style>:host{color:red}`+
				`</style></template></div>`, "t"), "red")
		check("and :host > p is a top-level element of its tree",
			colourIn(`<div><template shadowrootmode=open><style>:host > p{color:red}`+
				`</style><p id=t>x</p></template></div>`, "t"), "red")
		// THE HOST IS FEATURELESS FROM INSIDE: `div > p` does not match through
		// the `div` the tree hangs off; only `:host` names it.
		check("and a plain selector does not match the host",
			colourIn(`<div><template shadowrootmode=open><style>div > p{color:red}`+
				`</style><p id=t>x</p></template></div>`, "t"), "canvastext")
		// AND THE USER-AGENT SHEET STILL REACHES EVERY TREE, which is what the
		// cascade's origin rule is for: a `<p>` in a shadow tree is a block.
		dd := g.Expand(`<html><body><div><template shadowrootmode=open><p id=t>x</p>` +
			`</template></div></body></html>`)
		dd.Resolve(g)
		for _, el := range dd.Elements() {
			if dd.Attr(el, "id") == "t" {
				check("and the user-agent sheet reaches inside", dd.Value(el, "display"),
					"block")
			}
		}
		// SO `<details>`' DEFAULT SUMMARY IS A LIST ITEM, by §15.5.5's own
		// `:host summary` rule.
		dd = g.Expand(`<html><body><details><p>x</p></details></body></html>`)
		dd.Resolve(g)
		for _, el := range dd.Elements() {
			if dd.TagName(el) == "summary" {
				check("and a details' default summary is a closed disclosure list item",
					dd.Value(el, "display")+" "+dd.Value(el, "list-style-type"),
					"list-item disclosure-closed")
			}
		}
	}
	// AND A PARAGRAPH OF MORE THAN ONE TEXT BOX IS DRAWN, ONCE (D861). Until
	// then a paragraph with an inline element in it -- `a <em>b</em> c`, which
	// is most paragraphs -- or a `::before` beside its element's own text drew
	// NOTHING: the runs cover the whole paragraph and there was no one box to
	// file them under. They go under the FIRST text box now.
	check("a paragraph with an inline element draws all of its text once",
		fmt.Sprint(tjs(dtDoc(`<p>a<em>b</em>c</p>`))), "3")
	// AND THE FIRST TEXT BOX MAY BE INSIDE AN INLINE ELEMENT: a paragraph whose
	// only text is in an `<em>` has no text box of its own to file under.
	check("and a paragraph whose only text is inside an inline element draws it",
		fmt.Sprint(tjs(dtDoc(`<p><em>ab</em></p>`))), "2")
	check("and a ::before's text is drawn beside the element's own",
		fmt.Sprint(tjs(dtDoc(`<style>p::before{content:"xy"}</style><p>b</p>`))),
		"3")
	// THE ROWS ARE DIFFERENCES, because since D862 the summary draws its
	// DISCLOSURE TRIANGLE too, which this face lacks (it is `.notdef`) -- so an
	// absolute count would be a count of the face's gaps. Open minus closed is
	// the five glyphs of `hello`, whatever the marker draws.
	closedHi := tjs(dtDoc(`<details><summary>Hi</summary><p>hello</p></details>`))
	// AND WHITE SPACE IS COLLAPSED (D863), css-text-3 §4.1.1: until then the
	// text stage shaped the source as it stood, so a newline in a `<p>` was a
	// FORCED BREAK and `ab   cd` drew three spaces -- every document whose
	// source wraps its lines broke them where the source did.
	linesOf := func(body string) int {
		m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1)
		seen := map[string]bool{}
		for _, x := range m {
			seen[string(x[1])] = true
		}
		return len(seen)
	}
	{
		long := strings.Repeat("word ", 80)
		doc := func(css string) int {
			pdf := renderText(`<html><head><style>` + fontCSS + `body{margin:0}p{font:16px A;line-height:20px;margin:0;` + css + `}</style></head><body><p>` + long + `</p></body></html>`)
			m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(pdf, -1)
			seen := map[string]bool{}
			for _, x := range m {
				seen[string(x[1])] = true
			}
			return len(seen)
		}
		// A `width: auto` PARAGRAPH BREAKS TO ITS USED WIDTH (D865), which
		// is its container's -- here the page's 637.5 pixels -- and so breaks
		// exactly as one that declares that width. Until D865 the text stage
		// read the COMPUTED width, which for `auto` is a sentinel: the same
		// eighty words stacked into forty-one lines.
		check("a width: auto paragraph breaks to its container's width",
			fmt.Sprint(doc("") == doc("width:637.5px"), doc("") < doc("width:400px"),
				doc("")), "true true 6")
		check("and its own padding narrows it",
			fmt.Sprint(doc("padding:0 100px") == doc("width:437.5px")), "true")
		// AND A PERCENTAGE WIDTH IS OF THE CONTAINING BLOCK (D877), CSS 2.2
		// §10.2 -- every host read `50%` as `auto`, so a half-width paragraph
		// filled its line.
		check("a percentage width is its containing block's",
			fmt.Sprint(doc("width:50%") == doc("width:318.75px"), doc("width:50%") > doc("")),
			"true true")
		check("and a fractional one is read exactly",
			fmt.Sprint(doc("width:37.5%") == doc("width:239.0625px")), "true")
		// AND A `calc()` THAT MIXES ONE WITH A LENGTH (D906): `calc(50% -
		// 20px)` failed to resolve as a length and every host drew the box
		// nought wide. It is the percentage of the containing block with the
		// length added now. D1179 retains branching math until the real basis exists.
		check("a calc of a percentage and a length is both",
			fmt.Sprint(doc("width:calc(50% - 20px)") == doc("width:298.75px"),
				doc("width:calc(25% + 1em)") == doc("width:175.375px")), "true true")
		check("a min resolves its actual containing-block basis",
			fmt.Sprint(doc("width:min(50%, 60px)") == doc("width:60px")), "true")
		// AND A `calc()` WITH A PERCENTAGE IN A MARGIN, A PADDING OR A CLAMP
		// (D907), which were nought: each is its percentage plus its length.
		// `doc` COUNTS LINES, which a few pixels of margin do not change -- so
		// the edges are read by where the first glyph starts, and the clamp is
		// given a length large enough to move the breaks.
		startX := func(css string) string {
			pdf := renderText(`<html><head><style>` + fontCSS + `body{margin:0}p{font:16px A;line-height:20px;margin:0;` + css + `}</style></head><body><p>` + long + `</p></body></html>`)
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindSubmatch(pdf)
			if m == nil {
				return "none"
			}
			return string(m[1])
		}
		check("a calc margin, padding and clamp are each a percentage plus a length",
			fmt.Sprint(startX("margin-left:calc(10% + 5px)") == startX("margin-left:68.75px"),
				startX("padding-left:calc(10% - 5px)") == startX("padding-left:58.75px"),
				doc("width:600px;max-width:calc(25% + 200px)") == doc("width:359.375px")),
			"true true true")
		check("and a border-box calc width takes its edges off the sum",
			fmt.Sprint(doc("box-sizing:border-box;padding:0 10px;width:calc(50% - 20px)") ==
				doc("box-sizing:border-box;padding:0 10px;width:298.75px")), "true")
		// AND PERCENTAGE MARGINS AND PADDING ARE OF IT TOO (D881), CSS 2.2 §8.3
		// and §8.4 -- in BOTH axes, so a top margin of 10% is a tenth of the
		// WIDTH. All three read as nought before.
		check("a percentage padding is of the containing block's width",
			fmt.Sprint(doc("padding:0 10%") == doc("width:510px"), doc("padding:0 10%") > doc("")),
			"true true")
		check("and so is a percentage margin",
			fmt.Sprint(doc("margin:0 10%") == doc("width:510px")), "true")
		// AND §10.4's CLAMPS REACH THE PAGE (D882): `bl-inline-size` has applied
		// them since D755 and no host ever passed them, even as lengths.
		check("max-width narrows an auto-width box",
			fmt.Sprint(doc("max-width:400px") == doc("width:400px"), doc("max-width:400px") > doc("")),
			"true true")
		// AND `box-sizing: border-box` (D885): the sizes measure the border box,
		// so padding comes out of them -- and no host read the property.
		check("box-sizing: border-box takes the padding out of the width",
			fmt.Sprint(doc("width:400px;padding:0 50px;box-sizing:border-box") == doc("width:300px"),
				doc("width:400px;padding:0 50px;box-sizing:border-box") > doc("width:400px")),
			"true true")
		check("and out of a percentage width",
			fmt.Sprint(doc("width:50%;padding:0 20px;box-sizing:border-box") == doc("width:278.75px")),
			"true")
		check("and a percentage max-width is of the containing block",
			fmt.Sprint(doc("max-width:50%") == doc("width:318.75px")), "true")
		check("and min-width widens a box narrower than it",
			fmt.Sprint(doc("width:300px;min-width:500px") == doc("width:500px"),
				doc("width:300px;min-width:500px") < doc("width:300px")), "true true")
		topY := func(css string) string {
			m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindSubmatch(renderText(
				`<html><head><style>` + fontCSS + `body{margin:0}p{font:16px A;line-height:20px;margin:0;` +
					css + `}</style></head><body><p>x</p></body></html>`))
			if m == nil {
				return "none"
			}
			return string(m[1])
		}
		leftX := func(css string) string {
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindSubmatch(renderText(
				`<html><head><style>` + fontCSS + `body{margin:0}p{font:16px A;line-height:20px;margin:0;` +
					css + `}</style></head><body><p>x</p></body></html>`))
			if m == nil {
				return "none"
			}
			return string(m[1])
		}
		// AND `margin: 0 auto` CENTRES (D886): every host read an `auto` margin
		// as nought, so §10.3.3 never had one to solve for.
		check("margin: 0 auto centres a box of a definite width",
			fmt.Sprint(leftX("width:200px;margin:0 auto") == leftX("width:200px;margin-left:218.75px"),
				leftX("width:200px;margin:0 auto") != leftX("width:200px")), "true true")
		check("and margin-left: auto puts it at the end",
			fmt.Sprint(leftX("width:200px;margin-left:auto") == leftX("width:200px;margin-left:437.5px")),
			"true")
		check("and a percentage padding is added to the border, not in place of it",
			fmt.Sprint(leftX("border-left:10px solid;padding-left:10%") ==
				leftX("border-left:10px solid;padding-left:63.75px")), "true")
		// AND A PERCENTAGE HEIGHT IS OF A DEFINITE CONTAINING BLOCK'S (D883),
		// §10.5: the root's is the page area, so a 50% spacer pushes the text
		// twice as far as a 25% one -- and one inside an `auto`-height parent
		// is `auto` and pushes nothing.
		after := func(spacer string) float64 {
			m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindSubmatch(renderText(
				`<html><head><style>` + fontCSS + `html,body{margin:0;height:100%}` +
					`p{font:16px A;line-height:20px;margin:0}</style></head><body>` + spacer +
					`<p>x</p></body></html>`))
			if m == nil {
				return -1
			}
			v, _ := strconv.ParseFloat(string(m[1]), 64)
			return v
		}
		y0, y25, y50 := after(""), after(`<div style="height:25%"></div>`),
			after(`<div style="height:50%"></div>`)
		check("a percentage height is of the page area",
			fmt.Sprint(y25 < y0, math.Abs((y0-y50)-2*(y0-y25)) < 0.01), "true true")
		// AND §10.7's CLAMPS (D884): no host passed `min-height` or
		// `max-height`, and the model had no cell for either.
		check("min-height gives an empty box its height",
			fmt.Sprint(after(`<div style="min-height:100px"></div>`) ==
				after(`<div style="height:100px"></div>`), after(`<div style="min-height:100px"></div>`) < y0),
			"true true")
		check("and max-height caps a box its content would make taller",
			fmt.Sprint(after(`<div style="max-height:50px"><div style="height:200px"></div></div>`) ==
				after(`<div style="height:50px"></div>`)), "true")
		check("and a percentage min-height is of the containing block",
			fmt.Sprint(after(`<div style="min-height:25%"></div>`) == y25), "true")
		// AND §9.4.2's ZERO-HEIGHT LINE BOXES (D1019): a line holding no
		// text, no preserved white space, no inline with a non-zero
		// INLINE-AXIS margin, border or padding (css-inline-3's wording, and
		// Blink's and Gecko's test) and no other in-flow content, and not
		// ending in a forced break, is zero-height and does not exist for
		// §8.3.1 -- so a block holding only such a line collapses its margins
		// through itself. `zlGap` is the distance in px between the
		// baselines of two `x` paragraphs with 10px margins and `mid`
		// between them: 30 when `mid` is nothing at all.
		zlYs := func(body string) []float64 {
			var out []float64
			for _, m := range regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(renderText(
				`<html><head><style>`+fontCSS+`body{margin:0;display:contents}`+
					`p,div{font:16px A;line-height:20px}p{margin:10px 0}</style></head><body>`+body+`</body></html>`), -1) {
				v, _ := strconv.ParseFloat(string(m[1]), 64)
				out = append(out, v)
			}
			return out
		}
		zlGap := func(mid string) string {
			ys := zlYs(`<p>x</p>` + mid + `<p>x</p>`)
			if len(ys) != 2 {
				return fmt.Sprint("glyphs ", len(ys))
			}
			return fmt.Sprint((ys[0] - ys[1]) / 0.75)
		}
		check("two paragraphs' margins collapse to 10px (the control)", zlGap(``), "30")
		check("a paragraph holding only an empty span has no line, and margins collapse through it",
			zlGap(`<p><span></span></p>`), "30")
		check("and so does one holding only white space",
			zlGap(`<p>   </p>`), "30")
		check("and one holding only a <wbr>, which is a break opportunity and not content",
			zlGap(`<p><wbr></p>`), "30")
		check("and an empty <p> (the control)", zlGap(`<p></p>`), "30")
		check("but an empty span with inline padding keeps its line",
			zlGap(`<p><span style="padding:1px"></span></p>`), "60")
		check("and so does one with only an inline-axis margin",
			zlGap(`<p><span style="margin-left:1px"></span></p>`), "60")
		check("and one with a border and only collapsible white space inside",
			zlGap(`<p><span style="border-left:1px solid"> </span></p>`), "60")
		check("and block-axis padding alone does not (css-inline-3: inline-axis)",
			zlGap(`<p><span style="padding:1px 0"></span></p>`), "30")
		check("and a <br> forces a line, which ends in a forced break",
			zlGap(`<p><br></p>`), "60")
		check("and preserved white space is a line",
			zlGap(`<p style="white-space:pre"> </p>`), "60")
		// AND CLEARANCE IS ONE OF §8.3.1's SEPARATORS (D1019): a box holding a
		// child that got clearance does not collapse its margins through
		// itself -- it was taken as collapsed-through and the paragraph after
		// it drew at 10px, over the cleared child -- and a cleared child
		// that collapses through keeps its margin from reaching its parent's
		// bottom: 40px of float, the child's 20px inside, the parent's 10px
		// below (escaping, it would have collapsed with the 10px, 60). `zlTop`
		// is the first `x`'s baseline drop in px.
		zlTop := func(body string) string {
			ref, ys := zlYs(`<div>x</div>`), zlYs(body+`<div>x</div>`)
			if len(ref) != 1 || len(ys) != 1 {
				return "no glyph"
			}
			return fmt.Sprint((ref[0] - ys[0]) / 0.75)
		}
		zlFloat := `<div style="float:left;width:10px;height:40px"></div>`
		check("a box with a cleared child does not collapse through itself",
			zlTop(zlFloat+`<div style="margin:10px 0"><div style="clear:left"></div></div>`), "50")
		check("and a cleared collapsed-through last child's margin stays inside its parent",
			zlTop(zlFloat+`<div style="margin-bottom:10px"><div style="clear:left;margin-bottom:20px"></div></div>`), "70")
		check("and a cleared child with a height lets its margin escape (the control)",
			zlTop(zlFloat+`<div style="margin-bottom:10px"><div style="clear:left;height:1px;margin-bottom:10px"></div></div>`), "51")
		// AND AN IGNORED LINE IS ZERO-HEIGHT, not only non-existent for
		// §8.3.1: a `<wbr>` alone in a box with a top border, which does not
		// collapse through, leaves the box one pixel tall -- it was 21.
		check("and a line holding only a <wbr> takes no height in a box that does not collapse through",
			zlTop(`<div style="border-top:1px solid"><wbr></div>`), "1")
		check("and an empty block's margins still collapse through it (the control)",
			zlTop(`<div style="margin:10px 0"></div>`), "10")
		// AND A `calc()` WITH A PERCENTAGE IN THE BLOCK AXIS (D908): the size and
		// both clamps are the percentage of the definite height plus the length
		// -- 20px is 15pt further down than 25% alone.
		check("a calc height and min-height are a percentage plus a length",
			fmt.Sprint(math.Abs(after(`<div style="height:calc(25% + 20px)"></div>`)-(y25-15)) < 0.01,
				math.Abs(after(`<div style="min-height:calc(25% + 20px)"></div>`)-(y25-15)) < 0.01),
			"true true")
		// AND A BARE PERCENTAGE MAX-HEIGHT, which no row asked: its cell holds
		// `none` until it resolves, and `none` must not be added to it.
		check("a percentage max-height caps a box its content would make taller",
			fmt.Sprint(after(`<div style="max-height:10%"><div style="height:400px"></div></div>`) ==
				after(`<div style="height:10%"></div>`)), "true")
		check("and a calc max-height caps like the height it names",
			fmt.Sprint(after(`<div style="max-height:calc(10% + 30px)"><div style="height:400px"></div></div>`) ==
				after(`<div style="height:calc(10% + 30px)"></div>`)), "true")
		check("and a border-box height holds its padding",
			fmt.Sprint(after(`<div style="height:100px;padding-top:20px;box-sizing:border-box"></div>`) ==
				after(`<div style="height:100px"></div>`)), "true")
		check("and one inside an auto-height parent is auto",
			fmt.Sprint(after(`<section style="height:auto"><div style="height:50%"></div></section>`) == y0),
			"true")
		check("and a percentage top margin is of the width, not the height",
			fmt.Sprint(topY("margin-top:10%") == topY("margin-top:63.75px"),
				topY("margin-top:10%") != topY("")), "true true")
		// AND SO DOES ITS CONTAINER'S: the width handed down is the
		// container's CONTENT width, not its border box.
		inDiv := func() int {
			pdf := renderText(`<html><head><style>` + fontCSS + `body{margin:0}` +
				`div{padding:0 100px}p{font:16px A;line-height:20px;margin:0}` +
				`</style></head><body><div><p>` + long + `</p></div></body></html>`)
			m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(pdf, -1)
			seen := map[string]bool{}
			for _, x := range m {
				seen[string(x[1])] = true
			}
			return len(seen)
		}
		check("and a padded container narrows the paragraph inside it",
			fmt.Sprint(inDiv() == doc("width:437.5px")), "true")
		// AND A PERCENTAGE INSIDE A PERCENTAGE IS OF THE PARENT'S USED WIDTH.
		nested := func(outer, inner string) int {
			pdf := renderText(`<html><head><style>` + fontCSS + `body{margin:0}` +
				`p{font:16px A;line-height:20px;margin:0}` +
				`</style></head><body><div style="width:` + outer + `"><p style="width:` +
				inner + `">` + long + `</p></div></body></html>`)
			m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(pdf, -1)
			seen := map[string]bool{}
			for _, x := range m {
				seen[string(x[1])] = true
			}
			return len(seen)
		}
		check("and a percentage inside a percentage is of the parent's used width",
			fmt.Sprint(nested("50%", "50%") == doc("width:159.375px")), "true")
	}
	// AND `text-align` PLACES THE LINE (D866): `ln-offset` and `ln-align-of`
	// had been written since P3.11b and nothing called them, so every line
	// started at the content box's left edge.
	xOf := func(css string) float64 {
		m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindSubmatch(
			dtDoc(`<p style="` + css + `">ab</p>`))
		if m == nil {
			return -1
		}
		v, _ := strconv.ParseFloat(string(m[1]), 64)
		return v
	}
	left, right, centre := xOf("text-align:left"), xOf("text-align:right"),
		xOf("text-align:center")
	check("text-align: left starts the line at the content box's edge",
		fmt.Sprint(left), "0")
	check("and right ends it at the far edge",
		fmt.Sprint(right > 250 && right < 300), "true")
	check("and center halves the slack",
		fmt.Sprint(centre > 0 && (right-2*centre) < 1 && (right-2*centre) > -1), "true")
	check("and end is right in a left-to-right line",
		fmt.Sprint(xOf("text-align:end") == right), "true")
	check("and in a right-to-left one, left is the end",
		fmt.Sprint(xOf("text-align:left;direction:rtl") == left), "true")
	// AND `justify` STRETCHES EVERY LINE BUT THE LAST (D867): the slack goes
	// to the word separators, so a stretched line ENDS where a right-aligned
	// one does -- the same break, the same last glyph -- and the last line and
	// a one-line paragraph are drawn at the start (§7.3's `auto`).
	{
		lineXs := func(css string) (first, last []string) {
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`).FindAllSubmatch(
				dtDoc(`<p style="`+css+`">`+strings.Repeat("word ", 30)+`end</p>`), -1)
			if len(m) == 0 {
				return nil, nil
			}
			y0, yn := string(m[0][2]), string(m[len(m)-1][2])
			for _, x := range m {
				if string(x[2]) == y0 {
					first = append(first, string(x[1]))
				}
				if string(x[2]) == yn {
					last = append(last, string(x[1]))
				}
			}
			return first, last
		}
		jf, jl := lineXs("text-align:justify")
		rf, _ := lineXs("text-align:right")
		lf, ll := lineXs("text-align:left")
		check("text-align: justify ends a stretched line where right does",
			fmt.Sprint(len(jf) > 4 && len(jf) == len(rf) && jf[len(jf)-1] == rf[len(rf)-1]),
			"true")
		// AND THE REMAINDER IS GIVEN AWAY, NOT DROPPED: at an odd width the
		// slack does not divide among the separators, and a line whose
		// remainder was lost would end short of the margin.
		of, _ := lineXs("text-align:justify;width:397.3px")
		orr, _ := lineXs("text-align:right;width:397.3px")
		check("and at a width the slack does not divide, it still ends there",
			fmt.Sprint(len(of) > 4 && len(of) == len(orr) && of[len(of)-1] == orr[len(orr)-1]),
			"true")
		check("and starts it where left does, stretched between",
			fmt.Sprint(len(jf) > 4 && jf[0] == lf[0] && jf[len(jf)-1] != lf[len(lf)-1]),
			"true")
		check("and its last line is not stretched",
			fmt.Sprint(len(jl) > 0 && strings.Join(jl, " ") == strings.Join(ll, " ")),
			"true")
		check("and a one-line justified paragraph is drawn at the start",
			fmt.Sprint(xOf("text-align:justify") == left), "true")
		// AND THE LINE BEFORE A `<br>` IS A LAST LINE TOO.
		br := func(css string) string {
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindAllSubmatch(
				dtDoc(`<p style="`+css+`">a b<br>c</p>`), -1)
			out := []string{}
			for _, x := range m {
				out = append(out, string(x[1]))
			}
			return strings.Join(out, " ")
		}
		check("and the line before a br is not stretched",
			fmt.Sprint(br("text-align:justify") == br("text-align:left")), "true")
		// AND `text-indent` (D888), which no host read: the first line starts
		// that much further in, a percentage is of the paragraph's width, and
		// the other lines are not moved.
		check("text-indent moves the first line in",
			fmt.Sprint(xOf("text-indent:20px") == xOf("padding-left:20px"),
				xOf("text-indent:20px") != xOf("")), "true true")
		check("and a percentage text-indent is of the paragraph's width",
			fmt.Sprint(xOf("text-indent:10%") == xOf("padding-left:40px")), "true")
		_, il := lineXs("text-indent:50px")
		_, pl := lineXs("")
		check("and the lines after the first are not indented",
			fmt.Sprint(len(il) > 0 && len(pl) > 0 && il[0] == pl[0]), "true")
		// AND `letter-spacing` AND `word-spacing` (D891), which no host read:
		// the second glyph of `ab` moves by the letter spacing, and the glyph
		// after a space by the word spacing.
		secondX := func(css, text string) float64 {
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindAllSubmatch(
				dtDoc(`<p style="`+css+`">`+text+`</p>`), -1)
			if len(m) < 2 {
				return -1
			}
			v, _ := strconv.ParseFloat(string(m[len(m)-1][1]), 64)
			return v
		}
		check("letter-spacing moves each letter along",
			fmt.Sprint(math.Abs(secondX("letter-spacing:10px", "ab")-secondX("", "ab")-7.5) < 0.01),
			"true")
		check("and word-spacing moves the word after a space",
			fmt.Sprint(math.Abs(secondX("word-spacing:20px", "a b")-secondX("", "a b")-15) < 0.01),
			"true")
	}
	check("a newline in a paragraph's source is a space, not a break",
		fmt.Sprint(linesOf("<p>ab\ncd</p>"), tjs(dtDoc("<p>ab\ncd</p>"))), "1 5")
	check("and a run of spaces is one",
		fmt.Sprint(tjs(dtDoc("<p>ab   cd</p>"))), "5")
	check("and white space at the paragraph's ends is dropped",
		fmt.Sprint(tjs(dtDoc("<p>  ab  </p>"))), "2")
	// BUT `pre` KEEPS IT: its newline is the break the author wrote.
	check("but white-space: pre keeps the newline as a break",
		fmt.Sprint(linesOf("<p style=\"white-space:pre\">ab\ncd</p>")), "2")
	// AND AN INLINE'S OWN `white-space` GOVERNS ITS TEXT (D868): the paragraph
	// was collapsed by its block's value, so a `pre` span in a normal
	// paragraph lost its spaces. A preserved space is not COLLAPSIBLE, so a
	// collapsible one beside it survives -- §4.1.1's step 4 crosses an
	// inline's boundary only between two collapsible spaces.
	pre := func(s string) string { return `<span style="white-space:pre">` + s + `</span>` }
	check("a pre span keeps its spaces in a normal paragraph",
		fmt.Sprint(tjs(dtDoc(`<p>a`+pre("   ")+`b</p>`))), "5")
	check("and a normal span collapses in a pre paragraph",
		fmt.Sprint(tjs(dtDoc(`<p style="white-space:pre">a<span style="white-space:normal">   </span>b</p>`))), "3")
	check("and a collapsible space after a preserved one is kept",
		fmt.Sprint(tjs(dtDoc(`<p>a`+pre(" ")+` b</p>`))), "4")
	check("and one before a preserved one too",
		fmt.Sprint(tjs(dtDoc(`<p>a `+pre(" b")+`</p>`))), "4")
	check("and a preserved space at the paragraph's start is not trimmed",
		fmt.Sprint(tjs(dtDoc(`<p>`+pre("  a")+`</p>`))), "3")
	check("but two collapsible spaces across a span's edge are one",
		fmt.Sprint(tjs(dtDoc(`<p>a <span> b</span></p>`))), "3")
	// AND `text-transform` (D890): no host read it. The ToUnicode map names
	// every character a glyph stands for, so it says which case was drawn.
	has := func(pdf []byte, cp rune) bool {
		return bytes.Contains(pdf, []byte(fmt.Sprintf("<%04X>", cp)))
	}
	up := dtDoc(`<p style="text-transform:uppercase">ab</p>`)
	check("text-transform: uppercase draws capitals",
		fmt.Sprint(has(up, 'A'), has(up, 'B'), has(up, 'a')), "true true false")
	low := dtDoc(`<p style="text-transform:lowercase">AB</p>`)
	check("and lowercase draws small letters",
		fmt.Sprint(has(low, 'a'), has(low, 'A')), "true false")
	// AND TURKISH CASING (D911): under `lang="tr"` an uppercased `i` is `İ`,
	// so no plain `I` is drawn where one is without the language.
	check("uppercase in Turkish draws no plain I for an i",
		fmt.Sprint(has(dtDoc(`<p lang="tr" style="text-transform:uppercase">i</p>`), 'I'),
			has(dtDoc(`<p style="text-transform:uppercase">i</p>`), 'I')), "false true")
	// AND `full-width` COMBINES WITH A CASE (D910): `uppercase full-width`
	// draws no narrow `A` where `uppercase` alone does.
	wide := dtDoc(`<p style="text-transform:uppercase full-width">ab</p>`)
	check("and full-width widens the capitals uppercase makes",
		fmt.Sprint(has(wide, 'A'), has(wide, 0xFF21)), "false true")
	mixed := dtDoc(`<p>ab <span style="text-transform:uppercase">cd</span></p>`)
	check("and an inline's own value transforms only its text",
		fmt.Sprint(has(mixed, 'a'), has(mixed, 'C'), has(mixed, 'c')), "true true false")
	// AND A SPAN IS DRAWN IN ITS OWN COLOUR (D893): the runs were the
	// paragraph's, filed under its first text box in the paragraph's colour,
	// so a red `<span>` was black. Each text box has its own row now.
	span := dtDoc(`<p style="color:#000000">ab <span style="color:#ff0000">cd</span></p>`)
	check("a span is drawn in its own colour",
		fmt.Sprint(bytes.Contains(span, []byte("0.99609375 0 0 rg")),
			bytes.Contains(span, []byte("0 0 0 rg"))), "true true")
	check("and a hidden span draws nothing while the rest of its paragraph does",
		fmt.Sprint(tjs(dtDoc(`<p>ab <span style="visibility:hidden">cd</span></p>`))), "3")
	firstX := func(body string) string {
		m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindSubmatch(dtDoc(body))
		if m == nil {
			return "none"
		}
		return string(m[1])
	}
	check("and splitting a line by box moves no glyph",
		fmt.Sprint(firstX(`<p><span style="visibility:hidden">ab </span>cd</p>`) != firstX(`<p>cd</p>`)),
		"true")
	// AND A SPAN AT ITS OWN SIZE (D895): the paragraph was scaled by its own
	// `font-size`, so a `<span style="font-size:32px">` drew at 16. Its glyphs
	// are set in a `Tf` of its size now, and the text after it moves further.
	bigSpan := dtDoc(`<p>ab<span style="font-size:32px">cd</span>ef</p>`)
	check("a span is drawn at its own size",
		fmt.Sprint(regexp.MustCompile(` 24 Tf`).Match(bigSpan), regexp.MustCompile(` 12 Tf`).Match(bigSpan)),
		"true true")
	// AND A SPAN IN ITS OWN FACE (D898): every paragraph was shaped and drawn
	// in face nought, so a `<b>` in a document that declared a bold face was
	// drawn regular. Each element's family, weight, style and stretch pick its
	// face now, each run is shaped in it, and each face is its own font.
	faceDoc := func(faces, body string) []byte {
		return renderText(`<html><head><style>` + fontCSS + faces +
			`body{margin:0;display:contents}` +
			`p{font:16px A;line-height:20px;width:400px;margin:0}` +
			`</style></head><body>` + body + `</body></html>`)
	}
	const boldFace = `@font-face{font-family:A;font-weight:700;src:url(a.ttf)}`
	inFace := func(pdf []byte, f string) bool {
		return bytes.Contains(pdf, []byte("/"+f+" 12 Tf"))
	}
	bold := faceDoc(boldFace, `<p>ab <b>cd</b></p>`)
	check("a bold span is drawn in the bold face",
		fmt.Sprint(inFace(bold, "F0"), inFace(bold, "F1")), "true true")
	check("and each face is its own font",
		fmt.Sprint(bytes.Count(bold, []byte("/Subtype /Type0"))), "2")
	check("and with no bold face declared it stays in face nought",
		fmt.Sprint(inFace(dtDoc(`<p>ab <b>cd</b></p>`), "F1")), "false")
	onlyBold := faceDoc(boldFace, `<p><b>cd</b></p>`)
	check("and a face nothing drew is not embedded",
		fmt.Sprint(inFace(onlyBold, "F0"), inFace(onlyBold, "F1"),
			bytes.Count(onlyBold, []byte("/Subtype /Type0"))), "false true 1")
	italic := faceDoc(`@font-face{font-family:A;font-style:italic;src:url(a.ttf)}`,
		`<p>ab <i>cd</i></p>`)
	check("an italic span is drawn in the italic face",
		fmt.Sprint(inFace(italic, "F1")), "true")
	// AND A CHARACTER ITS FACE CANNOT DRAW FALLS BACK (D915): face A is
	// Liberation Sans, which has no Arabic, and face B the Noto Arabic subset.
	// A paragraph in A with a `ب` in it drew `.notdef` in A; the letter is
	// drawn in B now, the face that has it, and the rest stays in A.
	arabic, arErr := os.ReadFile(filepath.Join(os.Args[1], "..", "fonts",
		"NotoSansArabicSubset.ttf"))
	if arErr != nil || len(arabic) == 0 {
		fmt.Printf("  FAIL the Arabic font is unreadable: %v\n", arErr)
		fail++
	}
	twoFontsIn := func(faces, body string) []byte {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/t/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			if strings.HasSuffix(u, "/ar.ttf") {
				return resources.Outcome{Kind: resources.Found, Bytes: arabic}
			}
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		return readable(g.Render(`<html><head><style>`+faces+
			`body{margin:0;display:contents}p{font:16px A;line-height:20px;margin:0}`+
			`</style></head><body>`+body+`</body></html>`, nomeapi.Medium{
			Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		}))
	}
	twoFonts := func(body string) []byte {
		return twoFontsIn(fontCSS+`@font-face{font-family:B;src:url(ar.ttf)}`, body)
	}
	mixed2 := twoFonts("<p>ab \u0628</p>")
	check("a character its face cannot draw is drawn in one that can",
		fmt.Sprint(inFace(mixed2, "F0"), inFace(mixed2, "F1")), "true true")
	check("and text its face can draw stays in it",
		fmt.Sprint(inFace(twoFonts("<p>ab</p>"), "F1")), "false")
	// AND A FAMILY SPLIT BY `unicode-range` (D916): A is two files, one for
	// U+0 to U+60 and one for U+61 to U+7A -- both Liberation, at two URLs, so
	// each COULD draw every letter and only its range says which may. `!` is
	// the first file's and `a` the second's. (The Arabic subset cannot stand in
	// for the second: `hb-subset` kept only the ASCII its source had, and Noto
	// Sans Arabic has no Latin letters.)
	split := twoFontsIn(`@font-face{font-family:A;src:url(a.ttf);unicode-range:U+0-60}`+
		`@font-face{font-family:A;src:url(b.ttf);unicode-range:U+61-7A}`, "<p>! a</p>")
	check("a family split by unicode-range draws each character from its file",
		fmt.Sprint(inFace(split, "F0"), inFace(split, "F1")), "true true")
	fallback := faceDoc(`@font-face{font-family:B;src:url(a.ttf)}`,
		`<p>ab <span style="font-family:Nobody, B">cd</span></p>`)
	check("and a family list falls through to a family the document declared",
		fmt.Sprint(inFace(fallback, "F1")), "true")
	lastX := func(body string) float64 {
		m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindAllSubmatch(dtDoc(body), -1)
		if len(m) == 0 {
			return -1
		}
		v, _ := strconv.ParseFloat(string(m[len(m)-1][1]), 64)
		return v
	}
	// AND A LINE IS AS TALL AS ITS TALLEST INLINE (D896), CSS 2.1 §10.8: every
	// line had the paragraph's height, so a span with a larger `line-height`
	// overlapped the lines around it. The paragraph after it moves down, and the
	// small glyphs on its line sit on a lower baseline.
	yAt := func(body string, last bool) float64 {
		m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1)
		if len(m) == 0 {
			return -1
		}
		k := 0
		if last {
			k = len(m) - 1
		}
		v, _ := strconv.ParseFloat(string(m[k][1]), 64)
		return v
	}
	// AND A POSITIONED BOX IS DRAWN (P3.16): `Project` called neither `rd-fixed`
	// nor `rd-absolute`, so a `position: fixed` box drew nothing at all. It is
	// on every page now, and a `width: auto` one shrinks to fit (§10.3.7)
	// between its min- and max-content widths -- which were nought until D938,
	// so it would have been a box of no width with every word on its own line.
	{
		fx := `<div style="position:fixed;top:0;left:0"><p style="width:auto">hello world</p></div>`
		check("a fixed box with auto width holds its line on one line",
			fmt.Sprint(yAt(fx, false) == yAt(fx, true) && yAt(fx, false) > 0,
				lastX(fx) > 20), "true true")
		// AND ITS WIDTH IS THE LINE'S, which `right: 0` makes visible: the box
		// ends at the page area's right edge, so where its text STARTS is the
		// edge less the box's width. Against the same box at `width: 0`, the
		// line starts one line's width (about 60pt of `hello world`) further
		// left -- not nought further (no intrinsic sizes, D938) and not the
		// whole page further (a box that filled its containing block).
		firstX := func(body string) float64 {
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindSubmatch(dtDoc(body))
			if m == nil {
				return -1
			}
			v, _ := strconv.ParseFloat(string(m[1]), 64)
			return v
		}
		at := func(style string) string {
			return `<div style="position:fixed;` + style + `"><p style="width:auto">hello world</p></div>`
		}
		fit, none := firstX(at("top:0;right:0")), firstX(at("top:0;right:0;width:0"))
		check("and it shrinks to fit: at right: 0 its line ends at the page edge",
			fmt.Sprint(none-fit > 50, none-fit < 70), "true true")
		// AND `bottom: 0` IS THE PAGE AREA'S FOOT, a baseline within a line of it.
		foot := yAt(at("bottom:0;left:0"), false)
		check("a fixed box at bottom: 0 sits at the foot of the page",
			fmt.Sprint(foot > 0, foot < 15), "true true")
		// AND IT IS ON EVERY PAGE, §9.6.1: two pages of one glyph each and a
		// fixed box of two glyphs draw six, where one placement drew four.
		two := `<p style="break-after:page">a</p><p>b</p>` + at("top:0;left:0")
		check("and a fixed box is drawn on every page",
			fmt.Sprint(bytes.Count(dtDoc(strings.Replace(two, "hello world", "xy", 1)),
				[]byte(" Tj\n"))), "6")
		// AND AN ABSOLUTE ONE ONCE, offset from its containing block -- the
		// initial one here, the page area: 30px in and 10px down is 22.5pt and
		// 7.5pt, measured against a paragraph at the top of the flow.
		ab := `<p>x</p><div style="position:absolute;top:10px;left:30px"><p style="width:auto">hello world</p></div>`
		flowTop := yAt(`<p>x</p>`, false)
		check("an absolute box is placed by its offsets",
			fmt.Sprint(firstX(`<div style="position:absolute;top:10px;left:30px"><p style="width:auto">y</p></div>`),
				flowTop-yAt(ab, true)), "22.5 7.5")
		// AND `position: relative` SHIFTS A BOX AFTER LAYOUT (D940), CSS 2.1
		// §9.4.3: it offset nothing, so `left: 30px; top: 10px` drew the box
		// where the flow put it. Now it moves by 22.5pt and 7.5pt, its
		// descendants with it -- and the paragraph AFTER it does not move,
		// which is what makes it a shift and not a margin.
		rel := `<p>x</p><div style="position:relative;left:30px;top:10px"><p>y</p></div><p>z</p>`
		static := `<p>x</p><div><p>y</p></div><p>z</p>`
		ys := func(body string) []float64 {
			var out []float64
			for _, m := range regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1) {
				v, _ := strconv.ParseFloat(string(m[1]), 64)
				out = append(out, v)
			}
			return out
		}
		xs := func(body string) []float64 {
			var out []float64
			for _, m := range regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindAllSubmatch(dtDoc(body), -1) {
				v, _ := strconv.ParseFloat(string(m[1]), 64)
				out = append(out, v)
			}
			return out
		}
		// A POSITIONED BOX PAINTS AFTER THE FLOW (CSS 2.1 Appendix E), so the
		// shifted paragraph's glyph is the LAST one drawn: x, z, y.
		ry, sy, rx := ys(rel), ys(static), xs(rel)
		check("a relatively positioned box and its contents move by its offsets",
			fmt.Sprint(len(ry) == 3 && len(sy) == 3, rx[2], sy[1]-ry[2]), "true 22.5 7.5")
		check("and the box after it does not",
			fmt.Sprint(rx[0], rx[1], ry[0] == sy[0], ry[1] == sy[2]), "0 0 true true")
		// AND `right` ALONE MOVES IT LEFT, against a box already 40px in:
		// §9.4.3's `left = -right`.
		check("right: 10px alone moves it left",
			fmt.Sprint(firstX(`<div style="margin-left:40px"><p style="position:relative;right:10px">y</p></div>`)),
			"22.5")
		// AND A PERCENTAGE IS THE CONTAINING BLOCK'S (D966): `left: 10%` in a
		// 200px box is 20px, 15pt; `top: 10%` in a 100px-tall one is 10px
		// down, 7.5pt -- and in a box with no height of its own it is `auto`,
		// so nothing moves.
		check("a percentage offset is of the containing block",
			fmt.Sprint(firstX(`<div style="width:200px"><p style="position:relative;left:10%">y</p></div>`))+" / "+
				fmt.Sprint(ys(`<div style="height:100px"><p style="position:relative;top:10%">y</p></div>`)[0])+" / "+
				fmt.Sprint(ys(`<div><p style="position:relative;top:10%">y</p></div>`)[0]),
			"15 / 599.58984375 / 607.08984375")
		// AND THE CONTAINING BLOCK IS ITS CONTENT BOX: 10% beside 20px of
		// padding is of the 200px inside it, so 20px + 20px = 30pt.
		check("and the percentage is of the content box",
			fmt.Sprint(firstX(`<div style="width:200px;padding-left:20px"><p style="position:relative;left:10%">y</p></div>`)),
			"30")
		// AND A CONTAINER'S INLINE-START BORDER AND PADDING MOVE ITS CHILDREN
		// (D966): the block path added a child's own margin and never the
		// parent's edge, so `padding-left: 20px` on a `<div>` left its
		// paragraph at nought -- where flex and grid containers already
		// added it. Each of the three is 15pt now.
		check("a container's padding and border move its children",
			fmt.Sprint(firstX(`<div style="padding-left:20px"><p>y</p></div>`))+" / "+
				fmt.Sprint(firstX(`<div style="border-left:20px solid"><p>y</p></div>`))+" / "+
				fmt.Sprint(firstX(`<div style="margin-left:20px"><p>y</p></div>`)),
			"15 / 15 / 15")
		// AND AN ABSOLUTE BOX'S STATIC POSITION COLLAPSES ITS TOP MARGIN WITH
		// THE SIBLING BEFORE IT (D971): 20px and 30px are 30px, so after a
		// 20px line its text is 50px down; its own 30px alone is 50px too --
		// where it moved it nowhere -- and the sibling's 20px alone is 40px.
		check("an absolute box's static position collapses the margins above it",
			fmt.Sprint(ys(`<p style="margin-bottom:20px">x</p><div style="position:absolute;margin-top:30px"><p>y</p></div>`)[1])+" "+
				fmt.Sprint(ys(`<p>x</p><div style="position:absolute;margin-top:30px"><p>y</p></div>`)[1])+" "+
				fmt.Sprint(ys(`<p style="margin-bottom:20px">x</p><div style="position:absolute"><p>y</p></div>`)[1]),
			"569.58984375 569.58984375 577.08984375")
		check("and with no sibling before it its own top margin still counts",
			fmt.Sprint(ys(`<div style="position:absolute;margin-top:30px"><p>y</p></div><p>x</p>`)[1]),
			"584.58984375")
		// AND AN ABSOLUTE BOX INSIDE A RELATIVE ONE MOVES WITH ITS CONTAINING
		// BLOCK: 30px inside a box shifted 40px is 70px, 52.5pt.
		check("an absolute box inside a shifted relative one moves with it",
			fmt.Sprint(firstX(`<div style="position:relative;left:40px"><div style="position:absolute;top:0;left:30px"><p style="width:auto">y</p></div></div>`)),
			"52.5")
		// AND A FIXED BOX AT `bottom: 0` IS AT EACH PAGE'S OWN FOOT (D941): a
		// first page an inch shorter puts its glyphs at the same height above
		// that page's bottom as on the second -- where one room for every page
		// measured the first page's foot from the second's, an inch below it.
		{
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			pdf := readable(nomeapi.New(cfg).Render(`<html><head><style>`+fontCSS+
				`body{margin:0;display:contents}p{font:16px A;line-height:20px;margin:0}`+
				`</style></head><body><p style="break-after:page">a</p><p>b</p>`+
				`<div style="position:fixed;bottom:0;left:0"><p>y</p></div></body></html>`,
				nomeapi.Medium{Inline: 40800, FirstRoom: 52800 - 6144, NextRoom: 52800,
					Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}))
			var feet []string
			for _, m := range regexp.MustCompile(`1 0 0 1 -?[0-9.]+ (-?[0-9.]+) Tm`).FindAllSubmatch(pdf, -1) {
				feet = append(feet, string(m[1]))
			}
			got := fmt.Sprint(feet)
			if len(feet) == 4 {
				got = fmt.Sprint(feet[1] == feet[3], feet[1] != feet[0])
			}
			check("a fixed box at bottom: 0 is at each page's own foot", got, "true true")
		}
		// AND AN `auto` INSET IS THE STATIC POSITION (D942): an absolute box
		// with only `left` set, after a paragraph, starts a line below the
		// paragraph's -- not at the top of the page; and one with only `top`
		// set inside a box 40px in starts 40px in, 30pt.
		{
			after := ys(`<p>x</p><div style="position:absolute;left:0"><p style="width:auto">y</p></div>`)
			got := fmt.Sprint(after)
			if len(after) == 2 {
				got = fmt.Sprint(after[0] - after[1])
			}
			check("an absolute box with top: auto is where the flow would put it", got, "15")
			// AND PAST THE PARAGRAPH'S MARGIN: 20px of bottom margin is 15pt more.
			marg := ys(`<p style="margin-bottom:20px">x</p><div style="position:absolute;left:0"><p style="width:auto">y</p></div>`)
			got = fmt.Sprint(marg)
			if len(marg) == 2 {
				got = fmt.Sprint(marg[0] - marg[1])
			}
			check("and past the margin of the paragraph before it", got, "30")
			// AND CARRIED UP FROM A PARENT THAT IS ITSELF BELOW SOMETHING: the
			// box's parent is a div after the paragraph, and it has no earlier
			// sibling of its own.
			nested := ys(`<p>x</p><div><div style="position:absolute;left:0"><p style="width:auto">y</p></div></div>`)
			got = fmt.Sprint(nested)
			if len(nested) == 2 {
				got = fmt.Sprint(nested[0] - nested[1])
			}
			check("and carried up from a parent below the paragraph", got, "15")
			// AND AGAINST A CONTAINING BLOCK'S PADDING BOX: inside a relative
			// box with a 10px top border, after a paragraph of its own, the box
			// is one line below that paragraph -- and 7.5pt lower if the border
			// were counted twice.
			inside := ys(`<p>x</p><div style="position:relative;border-top:10px solid #ff0000"><p>w</p>` +
				`<div style="position:absolute;left:0"><p style="width:auto">y</p></div></div>`)
			got = fmt.Sprint(inside)
			if len(inside) == 3 {
				got = fmt.Sprint(inside[1] - inside[2])
			}
			check("and measured from its containing block's padding box", got, "15")
			// AND `top: 0` IS THE PADDING BOX'S TOP, below the containing
			// block's border: a 20px border puts the box 15pt below the
			// paragraph that starts the containing block's border box.
			bord := ys(`<div style="position:relative;border-top:20px solid #ff0000"><div style="position:absolute;top:0;left:0"><p style="width:auto">y</p></div></div><p>x</p>`)
			plain := ys(`<div style="position:relative"><div style="position:absolute;top:0;left:0"><p style="width:auto">y</p></div></div><p>x</p>`)
			got = fmt.Sprint(bord, plain)
			if len(bord) == 2 && len(plain) == 2 {
				got = fmt.Sprint(plain[1] - bord[1])
			}
			check("and top: 0 is below its containing block's border", got, "15")
			// AND AN ABSOLUTE BOX INSIDE ANOTHER IS PLACED FROM ITS CONTAINING
			// BLOCK'S PLACE, which is out of flow and has no parent fragment:
			// 10px inside a box 50px down is 60px down, as one box at 60px is.
			inner := yAt(`<div style="position:absolute;top:50px;left:0"><div style="position:absolute;top:10px;left:0"><p style="width:auto">y</p></div></div>`, false)
			flat := yAt(`<div style="position:absolute;top:60px;left:0"><p style="width:auto">y</p></div>`, false)
			check("an absolute box inside an absolute one is placed from it",
				fmt.Sprint(inner == flat, inner > 0), "true true")
			// AND A FIXED BOX WITH `top: auto` IS AT ITS STATIC POSITION TOO.
			fx := ys(`<p>x</p><div style="position:fixed;left:0"><p style="width:auto">y</p></div>`)
			got = fmt.Sprint(fx)
			if len(fx) == 2 {
				got = fmt.Sprint(fx[0] - fx[1])
			}
			check("and a fixed box with top: auto is where the flow would put it", got, "15")
			check("and one with left: auto is at its parent's content edge",
				fmt.Sprint(firstX(`<div style="padding-left:40px"><div style="position:absolute;top:0"><p style="width:auto">y</p></div></div>`)),
				"30")
		}
		// AND A PERCENTAGE INSET IS THE CONTAINING BLOCK'S (D943): `left: 50%`
		// on an absolute box in a 400px relative box 40px in is 240px, 180pt;
		// it read as `auto` and put the box at its static position, 30pt.
		check("a percentage inset is of the containing block",
			fmt.Sprint(firstX(`<div style="position:relative;margin-left:40px;width:400px;height:100px"><div style="position:absolute;top:0;left:50%"><p style="width:auto">y</p></div></div>`)),
			"180")
		// BUT A FIXED ONE DOES NOT: its containing block is the page area.
		check("and a fixed box inside one does not",
			fmt.Sprint(firstX(`<div style="position:relative;left:40px"><div style="position:fixed;top:0;left:30px"><p style="width:auto">y</p></div></div>`)),
			"22.5")
		// AND OVER-CONSTRAINED IN RIGHT-TO-LEFT, `right` WINS: 10px left and
		// 20px right in a box 40px in is 20px, 15pt -- where left-to-right is
		// 50px.
		check("an over-constrained right-to-left box takes its right offset",
			fmt.Sprint(firstX(`<div style="margin-left:40px"><p style="position:relative;left:10px;right:20px;direction:rtl;width:auto;text-align:left">y</p></div>`)),
			"15")
		// AND AN INLINE-LEVEL STATIC POSITION IS THE LINE THE TEXT STAGE PUT
		// ITS PLACEHOLDER ON (P3.16): `<span style="position:absolute">` among
		// a paragraph's inline content is gathered and anchored the same way
		// an inline float is (P3.13), and its static position is read off
		// that anchor instead of a walk over its parent's children -- which
		// a paragraph, one fragment with no block-level kids, never has. An
		// inline-block's own placement is already known-correct (D944) and
		// built from the same per-line offset, so it is the reference: with
		// both `top` and `left` auto, an abspos span draws exactly where an
		// inline-block in the same place would, on whichever line and at
		// whatever inline offset the text before it leaves.
		oneLine := func(tag string) string {
			return `<p>ab<span style="` + tag + `">X</span></p>`
		}
		check("an abspos span after text on the first line matches an inline-block there",
			fmt.Sprint(lastX(oneLine("position:absolute")) == lastX(oneLine("display:inline-block")),
				yAt(oneLine("position:absolute"), true) == yAt(oneLine("display:inline-block"), true)),
			"true true")
		twoLines := func(tag string) string {
			return `<p>ab<br>cd<span style="` + tag + `">X</span></p>`
		}
		check("and one after a br, on the second line",
			fmt.Sprint(lastX(twoLines("position:absolute")) == lastX(twoLines("display:inline-block")),
				yAt(twoLines("position:absolute"), true) == yAt(twoLines("display:inline-block"), true)),
			"true true")
		// AND EXPLICIT INSETS ARE UNCHANGED, regardless of its line: 30px and
		// 10px against the page area, as a block-level absolute box's are.
		explicitFlowTop := yAt(`<p>x</p>`, false)
		explicit := `<p>x</p><p>ab<span style="position:absolute;top:10px;left:30px">X</span></p>`
		check("an explicit offset inside inline content ignores its line",
			fmt.Sprint(lastX(explicit), explicitFlowTop-yAt(explicit, true)), "22.5 7.5")
		// AND RIGHT-TO-LEFT (P3.16's own open item): `rd-fx-one`'s ladder
		// picked `left` or `right` by the PAGE's own direction (`m.Dir`) and
		// not the STATIC-POSITION CONTAINING BLOCK's -- the box's own PARENT
		// -- which `nome.adjoin`'s new `af-dir` fact and `rd-statics` fixing
		// it into `rd-fx-dir` now carry. Both insets `auto` and an explicit
		// width throughout, so only the ladder's `hypo`/`rtl` branch is
		// exercised -- `text-align: left` pins the glyph to the box's own
		// content edge regardless of `direction`'s default alignment.
		rtlX := func(body string) string {
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			pdf := readable(nomeapi.New(cfg).Render(`<html><head><style>`+fontCSS+
				`body{margin:0;display:contents}p{font:16px A;line-height:20px}`+
				`</style></head><body>`+body+`</body></html>`,
				nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
					Mode: wm.WmHorizontalTb(), Dir: wm.WmRtl()}))
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindSubmatch(pdf)
			if m == nil {
				return "none"
			}
			return string(m[1])
		}
		// A POSITIONED ANCESTOR, not merely a `direction`, because an
		// unpositioned one is not a containing block at all (§10.1) and the
		// ladder would run against the initial containing block instead --
		// `width: auto`'s own escape hatch, not this leaf's.
		check("a block-level absolute box's auto left/right follow its own containing block's direction",
			fmt.Sprint(firstX(`<div style="position:relative;direction:rtl;width:200px">`+
				`<div style="position:absolute;width:50px;text-align:left"><p style="width:auto">x</p></div></div>`)),
			"112.5")
		check("and an ltr one is unchanged",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px">`+
				`<div style="position:absolute;width:50px;text-align:left"><p style="width:auto">x</p></div></div>`)),
			"0")
		// AND THE PAGE'S OWN DIRECTION DOES NOT LEAK IN: held at `rtl`
		// throughout (so whatever ITS OWN separate effect on the page is
		// stays constant across both), only the CONTAINING BLOCK's own
		// `direction` -- `ltr` here, `rtl` there -- moves the box, by
		// exactly the same amount an `ltr`-page document moves it.
		// (D1007: that separate effect WAS the leak -- `bl-inline-offset`
		// solved §10.3.3's over-constrained margin by the PAGE's direction,
		// so on an `rtl` page the `ltr` container itself sat flush right,
		// at 328.125pt and 440.625pt. It is solved in the containing
		// block's frame now, and the `ltr` root keeps the container at the
		// left: the same 0 and 112.5 as on an `ltr` page.)
		check("and a direction: rtl page's ltr container is unmoved by the ladder",
			rtlX(`<div style="position:relative;direction:ltr;width:200px">`+
				`<div style="position:absolute;width:50px;text-align:left"><p style="width:auto">x</p></div></div>`),
			"0")
		check("and its rtl container moves the same as on a direction: ltr page",
			rtlX(`<div style="position:relative;direction:rtl;width:200px">`+
				`<div style="position:absolute;width:50px;text-align:left"><p style="width:auto">x</p></div></div>`),
			"112.5")
		// AND THE INLINE-LEVEL STATIC POSITION (D989) SHARES THE SAME FIX:
		// `rd-statics` reads `rd-fx-dir` off the SAME box-tree parent either
		// way, a paragraph here rather than a block. The span is the first
		// thing on its line, so its anchor's own advance is nought and the
		// static position is the line's edge exactly.
		check("and an inline-level one follows its paragraph's direction",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px"><p style="direction:rtl;margin:0;width:auto">`+
				`<span style="position:absolute;width:10px;text-align:left">X</span></p></div>`)),
			"142.5")
		// AND FROM THE PARAGRAPH'S OWN RIGHT EDGE, NOT THE CONTAINING
		// BLOCK'S (D1007): this harness's `p` is 400px wide, overflowing the
		// 200px container, so its right edge -- where an rtl line starts --
		// is at 400px and the span at 390px, 292.5pt. The row above was
		// written with that 400px paragraph and read 142.5: the static
		// position was carried as if the parent's start edge were the
		// containing block's right edge, true only when the two coincide.
		check("and from the rtl paragraph's own right edge when it overflows its containing block",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px"><p style="direction:rtl;margin:0">`+
				`<span style="position:absolute;width:10px;text-align:left">X</span></p></div>`)),
			"292.5")
		check("and an ltr paragraph's is unchanged",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px"><p style="margin:0">`+
				`<span style="position:absolute;width:10px;text-align:left">X</span></p></div>`)),
			"0")
		// AND `rd-cb-origin` TAKES THE PHYSICAL LEFT BORDER (P3.16, a D1007
		// gap): the carried origin is line-left by construction (D1007), so
		// the border moving it from the border box to the padding box must
		// be the physical left one too -- `bm-border-inline-start` only when
		// the containing block's OWN direction is `ltr`, else its logical
		// END border (physically the left one in `rtl`). Before this it was
		// always the inline-start cell, the RIGHT border (30px) in an `rtl`
		// box, so `left: 0` read as flush against the wrong side's border.
		// 10px left border, 30px right, in a 200px (content-box) rtl
		// containing block (border box 240px, padding box [10, 210]):
		// `left: 0` is 10px (7.5pt) from the page's left edge, the padding
		// box's own left edge; `right: 0` on a 50px box ends flush with the
		// padding box's right edge (210px) and so starts at 160px (120pt).
		// The abspos box is given its own `direction: ltr` so this isolates
		// `rd-cb-origin` (keyed to the CONTAINING BLOCK's `af-dir`) from a
		// separate, pre-existing mismatch in `positionedRows`: it reads an
		// explicit `left`/`right` inset into the LOGICAL `rd-fx-inline-start`/
		// `-end` cells by the BOX'S OWN direction, where `rd-fx-one`'s ladder
		// (`po-inline`) expects them PHYSICAL (left, right) always -- so an
		// inherited-`rtl` box with an explicit single-sided inset reads the
		// wrong property today. Out of scope here (not one of the three
		// gaps asked for); left for a future leaf.
		check("an abspos box's left: 0 is from its rtl containing block's own left border",
			fmt.Sprint(firstX(`<div style="position:relative;direction:rtl;width:200px;`+
				`border-left:10px solid;border-right:30px solid">`+
				`<div style="position:absolute;direction:ltr;left:0;width:50px;text-align:left">`+
				`<p style="width:auto">y</p></div></div>`)),
			"7.5")
		check("and its right: 0 is from the same containing block's own right border",
			fmt.Sprint(firstX(`<div style="position:relative;direction:rtl;width:200px;`+
				`border-left:10px solid;border-right:30px solid">`+
				`<div style="position:absolute;direction:ltr;right:0;width:50px;text-align:left">`+
				`<p style="width:auto">y</p></div></div>`)),
			"120")
		// AND AN `ltr` CONTAINING BLOCK IS UNCHANGED -- its own inline-start
		// IS its left border already, the control that pins which side the
		// fix must leave alone (an unconditional swap, rather than one keyed
		// to the containing block's own `direction`, would move this too).
		check("and an ltr containing block's own left border is unchanged",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px;`+
				`border-left:10px solid;border-right:30px solid">`+
				`<div style="position:absolute;left:0;width:50px;text-align:left">`+
				`<p style="width:auto">y</p></div></div>`)),
			"7.5")
		// AND `POSITIONEDROWS` READS AN EXPLICIT INSET PHYSICALLY (the gap
		// recorded above, found at D1009 and closed here): it filled
		// `rd-fx-inline-start`/`-end` from `wm-physical(lg-inline-start/end,
		// mode, dirOf[el])` -- the POSITIONED BOX'S OWN direction -- but
		// `left`/`right` are physical CSS properties and `rd-fx-one`'s
		// ladder (`po-inline`) expects those two cells physical always; only
		// the over-constrained/auto resolution is direction-aware, and that
		// reads the CONTAINING BLOCK's `rd-fx-dir` (D997), not the box's
		// own. A 200px `ltr` containing block, a 50px `direction: rtl`
		// abspos box inside it: before this fix, a box's own `rtl` swapped
		// which raw property landed in which cell, so `left: 10px` alone
		// read as if `right: 10px` had been written (and vice versa).
		check("an rtl box's left: 10px is 10px from its ltr containing block's own left edge",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px">`+
				`<div style="position:absolute;direction:rtl;left:10px;width:50px;text-align:left">`+
				`<p style="width:auto">y</p></div></div>`)),
			"7.5")
		check("and its right: 10px is 10px from the same containing block's own right edge",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px">`+
				`<div style="position:absolute;direction:rtl;right:10px;width:50px;text-align:left">`+
				`<p style="width:auto">y</p></div></div>`)),
			"105")
		check("and an ltr box's left: 10px, as a control, lands the same place",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px">`+
				`<div style="position:absolute;direction:ltr;left:10px;width:50px;text-align:left">`+
				`<p style="width:auto">y</p></div></div>`)),
			"7.5")
		// AND OVER-CONSTRAINED STILL FOLLOWS THE CONTAINING BLOCK'S OWN
		// DIRECTION (D997/D1007), not the box's: `left: 10px` and
		// `right: 20px` both set on a 50px `direction: rtl` box, inside a
		// 200px `ltr` containing block -- §10.3.7 has the containing
		// block's `ltr` ignore `right`, so `left` wins at 10px, 7.5pt.
		// Before this fix, the swapped cells fed the ladder 20 (misread as
		// `left`) and 10 (misread as `right`), so the box's own `left: 10px`
		// never reached the computation at all and the box landed at 15pt.
		check("an over-constrained rtl box still honors its ltr containing block's left",
			fmt.Sprint(firstX(`<div style="position:relative;width:200px">`+
				`<div style="position:absolute;direction:rtl;left:10px;right:20px;`+
				`width:50px;margin:0;text-align:left">`+
				`<p style="width:auto">y</p></div></div>`)),
			"7.5")
	}
	// AND AN INLINE-BLOCK IS LAID OUT AND DRAWN (D944): its text was never
	// drawn at `width: auto` and drawn two million points off the page at a
	// definite width, because nothing laid its contents out and its atomic row
	// read an `auto` block size as a height. Now a `width: auto` one shrinks to
	// its text, so `a`, `bc` and `d` land exactly where `abcd` does.
	{
		tms := func(body string) string {
			return fmt.Sprint(regexp.MustCompile(`1 0 0 1 [0-9.]+ [0-9.]+ Tm`).FindAllString(string(dtDoc(body)), -1))
		}
		coords := func(body string, k int) []float64 {
			var out []float64
			for _, m := range regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1) {
				v, _ := strconv.ParseFloat(string(m[k]), 64)
				out = append(out, v)
			}
			return out
		}
		ys := func(body string) []float64 { return coords(body, 2) }
		firstX := func(body string) float64 {
			if xs := coords(body, 1); len(xs) > 0 {
				return xs[0]
			}
			return -1
		}
		check("an auto-width inline-block draws its text where the line would",
			fmt.Sprint(tms(`<p>a<span style="display:inline-block">bc</span>d</p>`) == tms(`<p>abcd</p>`)),
			"true")
		// AND ONE INSIDE ANOTHER (D967): the outer one was measured with the
		// inner one at nought, so its `d` drew over the inner one's `bc`. The
		// pass runs again while a shrunk width moves, one level a pass.
		check("and so does one nested in another",
			fmt.Sprint(tms(`<p>a<span style="display:inline-block"><span style="display:inline-block">bc</span></span>d</p>`) == tms(`<p>abcd</p>`))+" "+
				fmt.Sprint(tms(`<p>a<span style="display:inline-block">x<span style="display:inline-block"><span style="display:inline-block">bc</span></span></span>d</p>`) == tms(`<p>axbcd</p>`)),
			"true true")
		// AT A DEFINITE WIDTH ITS BACKGROUND IS ITS BORDER BOX -- 100px by one
		// 20px line, 75pt by 15pt -- and the text after it starts past it.
		wide := string(dtDoc(`<p>a<span style="display:inline-block;width:100px;background-color:#00ff00">bc</span>d</p>`))
		box := regexp.MustCompile(`([0-9.]+) ([0-9.]+) m\n([0-9.]+) [0-9.]+ l\n[0-9.]+ ([0-9.]+) l`).FindStringSubmatch(wide)
		got := "no fill"
		if box != nil {
			x0, _ := strconv.ParseFloat(box[1], 64)
			y0, _ := strconv.ParseFloat(box[2], 64)
			x1, _ := strconv.ParseFloat(box[3], 64)
			y1, _ := strconv.ParseFloat(box[4], 64)
			got = fmt.Sprint(x1-x0, y0-y1)
		}
		check("a definite-width inline-block's background is its border box", got, "75 15")
		check("and the text after it starts past it",
			fmt.Sprint(lastX(`<p>a<span style="display:inline-block;width:100px">bc</span>d</p>`)-
				firstX(`<p>a<span style="display:inline-block;width:100px">bc</span>d</p>`)), "81.6796875")
		// AND A NARROW ONE WRAPS INSIDE ITSELF: three lines in 30px, and the line
		// it sits on takes its LAST line's baseline, so `a` and `d` are level
		// with the third `bc` -- and the paragraph after it is pushed down by
		// the two lines above.
		narrow := ys(`<p>a<span style="display:inline-block;width:30px">bc bc bc</span>d</p><p>z</p>`)
		plain := ys(`<p>abcd</p><p>z</p>`)
		got = fmt.Sprint(narrow)
		if len(narrow) == 9 && len(plain) == 5 {
			got = fmt.Sprint(narrow[0] == narrow[5], narrow[0] == narrow[7], narrow[1]-narrow[3],
				plain[4]-narrow[8])
		}
		check("a narrow inline-block wraps and the line takes its last baseline", got, "true true 15 30")
		// AND ITS LAST BASELINE IS FOUND THROUGH BLOCK CHILDREN: two blocks
		// inside it put `a`, `d` and the second block's `y` on one baseline,
		// a line below the first block's `x`.
		twoBlocks := ys(`<p>a<span style="display:inline-block"><span style="display:block">x</span><span style="display:block">y</span></span>d</p>`)
		got = fmt.Sprint(twoBlocks)
		if len(twoBlocks) == 4 {
			lo, n := twoBlocks[0], 0
			for _, v := range twoBlocks {
				lo = math.Min(lo, v)
			}
			for _, v := range twoBlocks {
				if v == lo {
					n++
				}
			}
			got = fmt.Sprint(n)
		}
		check("and through its block children", got, "3")
		// AND ONE WHOSE `overflow` IS NOT `visible` SITS ON ITS BOTTOM MARGIN
		// EDGE (§10.8.1), so its own text is a descent above the line's.
		hid := ys(`<p>a<span style="display:inline-block;overflow:hidden">bc</span>d</p>`)
		got = fmt.Sprint(hid)
		if len(hid) == 4 {
			got = fmt.Sprint(hid[0] < hid[1], hid[0] == hid[3])
		}
		check("and one with overflow: hidden sits on its bottom edge", got, "true true")
		// AND IT IS NEVER NARROWER THAN ITS LONGEST WORD (§10.3.5's preferred
		// minimum): in a 20px paragraph its background is the word's width.
		tight := string(dtDoc(`<div style="width:20px"><p style="width:auto">a<span style="display:inline-block;background-color:#00ff00">bcbcbc</span>d</p></div>`))
		fill := regexp.MustCompile(`([0-9.]+) [0-9.]+ m\n([0-9.]+) [0-9.]+ l`).FindStringSubmatch(tight)
		got = "no fill"
		if fill != nil {
			x0, _ := strconv.ParseFloat(fill[1], 64)
			x1, _ := strconv.ParseFloat(fill[2], 64)
			got = fmt.Sprint(x1-x0 > 30)
		}
		check("and never narrower than its longest word", got, "true")
	}
	// AND A FLEX ROW IS LAID OUT AS ONE (D946): every `display: flex` box was
	// laid out as a block, its items stacked. Two items now sit side by side,
	// each its max-content wide, and the paragraph after the container is one
	// line down.
	{
		tm := func(body string) [][2]float64 {
			var out [][2]float64
			for _, m := range regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1) {
				x, _ := strconv.ParseFloat(string(m[1]), 64)
				y, _ := strconv.ParseFloat(string(m[2]), 64)
				out = append(out, [2]float64{x, y})
			}
			return out
		}
		at := func(body string, i int) string {
			got := tm(body)
			if i >= len(got) {
				return fmt.Sprint(got)
			}
			return fmt.Sprint(got[i][0], got[i][1])
		}
		item := func(style, text string) string {
			return `<p style="width:auto;` + style + `">` + text + `</p>`
		}
		row := `<div style="display:flex">` + item("", "ab") + item("", "cd") + `</div><p>z</p>`
		check("a flex row puts its items side by side",
			at(row, 2)+" / "+at(row, 4), "14.015625 607.08984375 / 0 592.08984375")
		// `flex: 1` ON BOTH SPLITS THE LINE: the second starts halfway across
		// the 478.125pt page.
		check("and flex: 1 shares the line",
			at(`<div style="display:flex">`+item("flex:1", "ab")+item("flex:1", "cdcdcd")+`</div>`, 2),
			"239.0625 607.08984375")
		// AND A LINE TOO LONG SHRINKS by the factors: two 300px items in a
		// 400px container are 200px each, so the second starts at 150pt --
		// and with `flex-shrink: 0` on the second the first takes all 200px
		// of the deficit and the second starts at 75pt.
		check("and an overfull line shrinks its items",
			at(`<div style="display:flex;width:400px"><p style="width:300px">ab</p><p style="width:300px">cd</p></div>`, 2)+" / "+
				at(`<div style="display:flex;width:400px"><p style="width:300px">ab</p><p style="width:300px;flex-shrink:0">cd</p></div>`, 2),
			"150 607.08984375 / 75 607.08984375")
		// AND THE GAP COMES OFF THE LINE BEFORE IT IS SHARED: two `flex: 1`
		// items and 20px between them are each (W - 15pt) / 2 wide.
		check("and the gap comes off the line before flexing",
			at(`<div style="display:flex;column-gap:20px">`+item("flex:1", "ab")+item("flex:1", "cd")+`</div>`, 2),
			fmt.Sprint((478.125-15)/2+15, " 607.08984375"))
		// AND A MARGIN COMES OFF THE FREE SPACE BEFORE IT IS SHARED: two
		// `flex: 1` items, the first with 40px (30pt) before it, are each
		// (W - 30pt) / 2 wide, not W / 2.
		check("and margins come off the free space before flexing",
			at(`<div style="display:flex">`+item("flex:1;margin-left:40px", "ab")+item("flex:1", "ab")+`</div>`, 2),
			fmt.Sprint(30+(478.125-30)/2, " 607.08984375"))
		// AND AN ITEM'S OWN MARGIN IS PART OF ITS OUTER SIZE: 20px before
		// the first puts its text 15pt in and the second 15pt further on.
		check("and an item's margin is kept",
			at(`<div style="display:flex">`+item("margin-left:20px", "ab")+item("", "cd")+`</div>`, 0)+" / "+
				at(`<div style="display:flex">`+item("margin-left:20px", "ab")+item("", "cd")+`</div>`, 2),
			"15 607.08984375 / 29.015625 607.08984375")
		// CD18, Flexbox 8.1 and 9.6 step 1: auto cross-axis margins take the
		// free space. A column item with `margin:0 auto` is not stretched
		// (9.4 step 11) but fit-content, "ab" 14.015625pt, so it starts at
		// (478.125-14.015625)/2; with only margin-left auto, at the end; with
		// only margin-right auto, at the start (the control). In a 100px row,
		// `margin:auto 0` puts the item halfway between its flex-start and
		// flex-end places (margins 0 in all three).
		cd18x:=func(s string) string { return strings.Fields(s)[0] }
		cd18y:=func(s string) float64 { v,_:=strconv.ParseFloat(strings.Fields(s)[1],64); return v }
		cd18col:=`<div style="display:flex;flex-direction:column">`
		check("CD18: a column item's auto inline margins centre it",cd18x(at(cd18col+item("margin:0 auto","ab")+`</div>`,0)),fmt.Sprint((478.125-14.015625)/2))
		check("CD18: a column item's auto start margin puts it at the end",cd18x(at(cd18col+item("margin:0 0 0 auto","ab")+`</div>`,0)),fmt.Sprint(478.125-14.015625))
		check("CD18: a column item's auto end margin keeps it at the start",cd18x(at(cd18col+item("margin:0 auto 0 0","ab")+`</div>`,0)),"0")
		cd18start:=cd18y(at(`<div style="display:flex;height:100px">`+item("margin:0;align-self:flex-start","ab")+`</div>`,0))
		cd18end:=cd18y(at(`<div style="display:flex;height:100px">`+item("margin:0;align-self:flex-end","ab")+`</div>`,0))
		check("CD18: a row item's auto block margins centre it in the line",fmt.Sprint(cd18y(at(`<div style="display:flex;height:100px">`+item("margin:auto 0","ab")+`</div>`,0))),fmt.Sprint((cd18start+cd18end)/2))
		// CD19, HTML 15.3.4 (`br { display-outside: newline }`, `wbr {
		// display-outside: break-opportunity }`) and css-flexbox-1 4: a br or
		// wbr is a break inside the container's child text run, not an item
		// of its own, so `ab<br>cd` is one anonymous item of two lines ("c"
		// at the start, one 20px line, 15pt, down); `ab<wbr>cd` in a 1px
		// container shrinks to "ab" and breaks there; and a lone br between
		// two items is a run of white space, no item, so one 20px gap (15pt)
		// follows "ab" (14.015625pt), not two. A span stays an item of its
		// own (the control).
		check("CD19: a br breaks a flex container's anonymous item",at(`<div style="display:flex;line-height:20px">ab<br>cd</div>`,2),"0 592.08984375")
		check("CD19: a wbr is a break opportunity in it",at(`<div style="display:flex;line-height:20px;width:1px">ab<wbr>cd</div>`,2),"0 592.08984375")
		check("CD19: a lone br between items is no item",at(`<div style="display:flex;column-gap:20px">`+item("","ab")+`<br>`+item("","cd")+`</div>`,2),"29.015625 607.08984375")
		check("CD19: a span is still an item of its own",at(`<div style="display:flex;line-height:20px">ab<span>cd</span></div>`,0),"14.015625 607.08984375")
		// AND `stretch`, THE INITIAL VALUE, MAKES AN ITEM AS TALL AS ITS LINE
		// (D947): a 20px item's green background beside a 60px one is 60px,
		// 45pt -- and 15pt with `align-self: flex-start`.
		fillH := func(body string) string {
			m := regexp.MustCompile(`[0-9.]+ ([0-9.]+) m\n[0-9.]+ [0-9.]+ l\n[0-9.]+ ([0-9.]+) l`).FindStringSubmatch(string(dtDoc(body)))
			if m == nil {
				return "no fill"
			}
			a, _ := strconv.ParseFloat(m[1], 64)
			b, _ := strconv.ParseFloat(m[2], 64)
			return fmt.Sprint(a - b)
		}
		// CD11, Flexbox 9.2/9.3 and 9.4 step 8: an auto-height container is
		// clamped by its own min-height. A 100px min-height row centres its
		// item halfway between its flex-start and flex-end places; a column
		// with justify-content:center does the same along its main axis, and
		// a flex:1 column item fills it (its background 100px, 75pt). The
		// control without min-height keeps the item at the start.
		cd11y:=func(s string) float64 { v,_:=strconv.ParseFloat(strings.Fields(s)[1],64); return v }
		cd11s:=cd11y(at(`<div style="display:flex;height:100px">`+item("margin:0;align-self:flex-start","ab")+`</div>`,0))
		cd11e:=cd11y(at(`<div style="display:flex;height:100px">`+item("margin:0;align-self:flex-end","ab")+`</div>`,0))
		check("CD11: a min-height row's single line is that tall",fmt.Sprint(cd11y(at(`<div style="display:flex;min-height:100px;align-items:center">`+item("margin:0","ab")+`</div>`,0))),fmt.Sprint((cd11s+cd11e)/2))
		check("CD11: a min-height column centres along its main axis",fmt.Sprint(cd11y(at(`<div style="display:flex;flex-direction:column;min-height:100px;justify-content:center">`+item("margin:0","ab")+`</div>`,0))),fmt.Sprint((cd11s+cd11e)/2))
		check("CD11: a min-height column's flex:1 item fills it",fillH(`<div style="display:flex;flex-direction:column;min-height:100px">`+item("margin:0;flex:1;background-color:#00ff00","ab")+`</div>`),"75")
		check("CD11: without min-height the column is its content",fmt.Sprint(cd11y(at(`<div style="display:flex;flex-direction:column;justify-content:center">`+item("margin:0","ab")+`</div>`,0))),fmt.Sprint(cd11s))
		// CD11, Flexbox 9.8 and 9.4 step 11: a flexed or stretched item's
		// size is definite, so an item that is itself a flex container lays
		// its own items out against it. A flex:1 column inside a 100px
		// column centres its item with justify-content (halfway, as above);
		// a column stretched by a 100px row gives its flex:1 item the whole
		// 75pt; a flex:1 row's align-items:center has the 100px line. The
		// control: in a column with no height nothing is flexed, and the
		// item stays at the start.
		cd11n:=`<div style="flex:1;display:flex;flex-direction:column;justify-content:center">`+item("margin:0","ab")+`</div>`
		check("CD11: a flexed column item justifies against its flexed size",fmt.Sprint(cd11y(at(`<div style="display:flex;flex-direction:column;height:100px">`+cd11n+`</div>`,0))),fmt.Sprint((cd11s+cd11e)/2))
		check("CD11: a stretched column item's flex:1 item fills it",fillH(`<div style="display:flex;height:100px"><div style="display:flex;flex-direction:column">`+item("margin:0;flex:1;background-color:#00ff00","ab")+`</div></div>`),"75")
		check("CD11: a flexed row item's line is its flexed size",fmt.Sprint(cd11y(at(`<div style="display:flex;flex-direction:column;height:100px"><div style="flex:1;display:flex;align-items:center">`+item("margin:0","ab")+`</div></div>`,0))),fmt.Sprint((cd11s+cd11e)/2))
		check("CD11: an unflexed column item keeps its content size",fmt.Sprint(cd11y(at(`<div style="display:flex;flex-direction:column">`+cd11n+`</div>`,0))),fmt.Sprint(cd11s))
		// And in a window (P8.9 CD11's paginated half, D1255 left it): a
		// wrapping row whose second line is moved to the next page (an 825px
		// page, a 700px spacer and a 100px first line) lays its stretched
		// column item out at the line's 100px there too, so "ab" is centred
		// where it is in the same line at the top of a page.
		cd11line:=`<div style="height:100px;width:50px"></div><div style="display:flex;flex-direction:column;justify-content:center">`+item("margin:0","ab")+`</div>`
		check("CD11: a paginated wrapping row's stretched column item justifies against its line",fmt.Sprint(cd11y(at(`<div style="height:700px"></div><div style="display:flex;flex-wrap:wrap"><div style="width:100%;height:100px"></div>`+cd11line+`</div>`,0))),fmt.Sprint(cd11y(at(`<div style="display:flex;flex-wrap:wrap">`+cd11line+`</div>`,0))))
		// CD24, CSS 2.1 8.4 and 8.3.1: a percentage padding resolves against
		// the containing block's inline size (637.5px here), and a box with
		// non-zero block-start or block-end padding does not collapse through.
		// An empty `padding-top:10%` box is 63.75px (47.8125pt) tall, so the
		// paragraph after it starts that far down, and the same for
		// `padding-bottom`; a child's 20px top margin no longer escapes past
		// the padding to join the paragraph above's 20px bottom margin, so
		// "cd" is 20+63.75+20px below "ab"'s line, not 20+63.75. `0%` is no
		// padding at all (the control).
		check("CD24: an empty box's percentage padding-top is its height",at(`<div style="padding-top:10%"></div>`+item("","ab"),0),fmt.Sprint("0 ",607.08984375-47.8125))
		check("CD24: and its percentage padding-bottom",at(`<div style="padding-bottom:10%"></div>`+item("","ab"),0),fmt.Sprint("0 ",607.08984375-47.8125))
		check("CD24: a percentage padding-top keeps a child's margin in",at(item("margin-bottom:20px","ab")+`<div style="padding-top:10%">`+item("margin-top:20px","cd")+`</div>`,2),fmt.Sprint("0 ",607.08984375-15-15-47.8125-15))
		check("CD24: a 0% padding is none",at(`<div style="padding-top:0%"></div>`+item("","ab"),0),"0 607.08984375")
		// CD20, css-grid-2 12.8: an auto-height grid with a definite
		// min-height stretches its auto rows to fill it. One auto row is the
		// whole 100px (its item's background 75pt); two share the 60px of
		// slack, so the second starts 50px (37.5pt) down; with
		// align-content:center a 20px row sits 40px (30pt) down, and the
		// grid itself is 100px tall (CSS 2.1 10.7), so what follows starts
		// 75pt down. A
		// min-height below the rows' own height changes nothing (the
		// control), and an explicit 20px row is not stretched.
		cd20g:=`<div style="display:grid;min-height:100px`
		check("CD20: a min-height grid's auto row fills it",fillH(cd20g+`">`+item("background-color:#00ff00","ab")+`</div>`),"75")
		check("CD20: two auto rows share its slack",at(cd20g+`">`+item("","ab")+item("","cd")+`</div>`,2),fmt.Sprint("0 ",607.08984375-37.5))
		check("CD20: align-content centres the rows in it",at(cd20g+`;align-content:center">`+item("","ab")+`</div>`,0),fmt.Sprint("0 ",607.08984375-30))
		check("CD20: and the grid is as tall as its min-height",at(cd20g+`;align-content:center">`+item("","ab")+`</div>`+item("","cd"),2),fmt.Sprint("0 ",607.08984375-75))
		check("CD20: a smaller min-height changes nothing",fillH(`<div style="display:grid;min-height:10px">`+item("background-color:#00ff00","ab")+`</div>`),"15")
		check("CD20: a smaller min-height does not move centred rows",at(`<div style="display:grid;min-height:10px;align-content:center">`+item("","ab")+`</div>`,0),"0 607.08984375")
		check("CD20: an explicit row is not stretched",fillH(cd20g+`;grid-template-rows:20px auto">`+item("background-color:#00ff00","ab")+item("","cd")+`</div>`),"15")
		// CD12, css-multicol-1 6.1: a `column-span: all` child splits its
		// multicol container into column sets above and below it, and spans
		// the container's whole width. Two columns of 318.75px (239.0625pt):
		// "ab" and "cd" balance into the first set's two columns, the
		// spanner "ef" is the next line across both, and "gh"/"ij" balance
		// into the second set below it; a right-aligned spanner ends at the
		// container's end, not its column's. `column-span: none` is the
		// plain container (the control), and the column rule is drawn in
		// each set (two green rules, not one). A set that opens with an
		// empty box and a three-line paragraph whose top margin a second
		// column would truncate does not leave its first column empty
		// (css-break-3 4.4): "aaaa" starts the first column, 20px (15pt) down.
		cd12:=func(span string) string {
			return `<div style="columns:2;column-gap:0">`+item("","ab")+item("","cd")+`<p style="width:auto;margin:0;`+span+`">ef</p>`+item("","gh")+item("","ij")+`</div>`
		}
		check("CD12: a spanner splits the columns into sets",at(cd12("column-span:all"),4)+" / "+at(cd12("column-span:all"),6)+" / "+at(cd12("column-span:all"),8),"0 592.08984375 / 0 577.08984375 / 239.0625 577.08984375")
		check("CD12: a spanner is the container's whole width",strings.Fields(at(cd12("column-span:all;text-align:right"),4))[0],strings.Fields(at(`<p style="width:auto;margin:0;text-align:right">ef</p>`,0))[0])
		check("CD12: column-span none is the plain container",at(cd12("column-span:none"),4),at(`<div style="columns:2;column-gap:0">`+item("","ab")+item("","cd")+`<p style="width:auto;margin:0">ef</p>`+item("","gh")+item("","ij")+`</div>`,4))
		check("CD12: each column set draws its rule",fmt.Sprint(strings.Count(string(dtDoc(`<div style="column-rule:2px solid #00ff00;`+cd12("column-span:all")[len(`<div style="`):])), "0 0.99609375 0 rg")),"2")
		check("CD12: a set's first column is not left empty",at(`<div style="columns:2;column-gap:0"><div></div><p style="width:auto;margin:20px 0 0">aaaa bbbb cccc dddd eeee ffff gggg hhhh iiii</p></div>`,0),"0 592.08984375")
		// CD15, css-pseudo-4 2.2 and 2.5: ::first-letter styles the first
		// letter of a block container's first line. At 32px "b" starts where
		// it does after a 32px span's "a"; the colour is drawn; a floated
		// 40px drop cap puts "b" beside it, where a 40px floated span puts it,
		// on the FIRST line (an out-of-flow placeholder is no
		// part of its line's height, CSS 2.1 10.8); `width`, which 2.5 does
		// not let the pseudo-element have, is ignored; a div's first letter
		// is its first paragraph's. An inline element has none (the
		// control).
		fl1:=func(body string) float64 { v,_:=strconv.ParseFloat(strings.Fields(at(body,1))[0],64); return v }
		fly:=func(body string) string { return strings.Fields(at(body,1))[1] }
		cd15a:=fl1(item("","ab"))
		cd15big:=fl1(`<p style="width:auto"><span style="font-size:32px">a</span>b</p>`)
		cd15cap:=fl1(`<p style="width:auto"><span style="float:left;font-size:40px;line-height:40px">a</span>b</p>`)
		check("CD15: ::first-letter takes its own font size",fmt.Sprint(fl1(`<style>p::first-letter{font-size:32px}</style>`+item("","ab"))),fmt.Sprint(cd15big))
		check("CD15: and its colour",fmt.Sprint(strings.Contains(string(dtDoc(`<style>p::first-letter{color:#ff0000}</style>`+item("","ab"))),"0.99609375 0 0 rg")),"true")
		check("CD15: a floated first letter is a drop cap beside the first line",fmt.Sprint(fl1(`<style>p::first-letter{float:left;font-size:40px;line-height:40px}</style>`+item("","ab")))+" "+fly(`<style>p::first-letter{float:left;font-size:40px;line-height:40px}</style>`+item("","ab")),fmt.Sprint(cd15cap," 607.08984375"))
		check("CD15: a property it may not have is ignored",fmt.Sprint(fl1(`<style>p::first-letter{float:left;width:100px}</style>`+item("","ab"))),fmt.Sprint(cd15a))
		check("CD15: a div's first letter is its first paragraph's",fmt.Sprint(fl1(`<style>div::first-letter{font-size:32px}</style><div>`+item("","ab")+`</div>`)),fmt.Sprint(cd15big))
		check("CD15: an inline element has none",fmt.Sprint(fl1(`<style>span::first-letter{font-size:32px}</style><p style="width:auto"><span>ab</span></p>`)),fmt.Sprint(cd15a))
		// CD15, css-pseudo-4 2.1 and 2.5: ::first-line styles the inline
		// content of a block container's first formatted line and nothing
		// after it -- in a 30px paragraph "ab cd" is two lines, the first at
		// 32px as a 32px span puts it and the second at 16px; the line is
		// broken with its text styled, so at 70px, where an unstyled "cd"
		// would still fit beside the 32px "ab ", it starts the second line
		// (the reference breaks with a <br>); a child's own colour wins over
		// the one it would inherit from the line; a div's first line is its
		// first paragraph's. A first letter in ::before content is the
		// ::before's (2.2.2). An inline element has no first line (the
		// control).
		tmAll:=func(body string) string { return fmt.Sprint(tm(body)) }
		ends:=func(body string) string { g:=tm(body); if len(g)<4 { return fmt.Sprint(g) }; return fmt.Sprint(g[0],g[1],g[len(g)-2],g[len(g)-1]) }
		check("CD15: ::first-line styles the first line and only it",tmAll(`<style>p::first-line{font-size:32px}</style><p style="width:30px">ab cd</p>`),tmAll(`<p style="width:30px"><span style="font-size:32px">ab </span>cd</p>`))
		check("CD15: the first line ends where its styled text breaks",ends(`<style>p::first-line{font-size:32px}</style><p style="width:70px">ab cd</p>`),ends(`<p style="width:70px"><span style="font-size:32px">ab </span><br>cd</p>`))
		check("CD15: a child's own colour wins on the first line",fmt.Sprint(strings.Contains(string(dtDoc(`<style>p::first-line{color:#ff0000}</style>`+item("","ab<span style=\"color:#00ff00\">cd</span>"))),"0.99609375 0 0 rg"),strings.Contains(string(dtDoc(`<style>p::first-line{color:#ff0000}</style>`+item("","ab<span style=\"color:#00ff00\">cd</span>"))),"0 0.99609375 0 rg")),"true true")
		check("CD15: a div's first line is its first paragraph's",tmAll(`<style>div::first-line{font-size:32px}</style><div>`+item("","ab")+`</div>`),tmAll(`<p style="width:auto"><span style="font-size:32px">ab</span></p>`))
		tmSorted:=func(body string) string { g:=tm(body); sort.Slice(g,func(i,j int) bool { if g[i][1]!=g[j][1] { return g[i][1]>g[j][1] }; return g[i][0]<g[j][0] }); return fmt.Sprint(g) }
		check("CD15: a first letter in ::before content is the ::before's",tmSorted(`<style>p::before{content:"ab"}p::first-letter{font-size:32px}</style>`+item("","cd")),tmSorted(`<p style="width:auto"><span style="font-size:32px">a</span>bcd</p>`))
		check("CD15: an inline element has no first line",tmAll(`<style>span::first-line{font-size:32px}</style><p style="width:auto"><span>ab</span></p>`),tmAll(item("","ab")))
		// CD30: a node generation makes after the host filled the used-value
		// rows (a ::first-letter's span) has no row: its dense index fell in
		// the sparse tail a `text-overflow` cell appends, and a universal
		// ::first-letter read garbage there and panicked. The letters are
		// drawn red and nothing panics (a div's first letter made the span
		// its paragraph's then walked). A cell's own first letter, the
		// control.
		cd30:=func(body string) (got string) {
			defer func(){ if r:=recover(); r!=nil { got=fmt.Sprint("panic: ",r) } }()
			return fmt.Sprint(strings.Contains(string(dtDoc(body)),"0.99609375 0 0 rg"))
		}
		check("CD30: nested ::first-letters beside sparse rows do not panic",cd30(`<style>div::first-letter,p::first-letter{color:#ff0000}td{text-overflow:ellipsis}</style><div><p>ab</p></div><table><tr>`+strings.Repeat(`<td></td>`,20)+`</tr></table>`),"true")
		check("CD30: a first letter in a cell after them",cd30(`<style>td::first-letter{color:#ff0000}td{text-overflow:ellipsis}</style><table><tr>`+strings.Repeat(`<td></td>`,20)+`<td>ab</td></tr></table>`),"true")
		// CD34, css-flexbox-1 7.1.1: "A unitless zero that is not already
		// preceded by two flex factors must be interpreted as a flex
		// factor" -- so after two it is the basis, and `flex: 1 1 0` shares
		// a row equally as `1 1 0px` does: "cdcdcd" starts halfway across
		// the 478.125pt page. `flex: 1 0` (a zero factor, basis 0%) the
		// same, the control.
		cd34:=func(f string) string { return at(`<div style="display:flex">`+item("flex:"+f,"ab")+item("flex:"+f,"cdcdcd")+`</div>`,2) }
		check("CD34: flex 1 1 0 is a zero basis",cd34("1 1 0"),"239.0625 607.08984375")
		check("CD34: as 1 1 0px is",cd34("1 1 0px"),"239.0625 607.08984375")
		check("CD34: a zero after one factor is a factor",cd34("1 0"),"239.0625 607.08984375")
		check("CD34: a non-zero number after two factors is no basis",cd34("1 1 2"),at(`<div style="display:flex">`+item("","ab")+item("","cdcdcd")+`</div>`,2))
		// CD32, css-flexbox-1 9.9.1: a row flex container's max-content size
		// sums its items' max-content contributions and its gaps, so a row
		// that is itself a flex item (of a row or a column) lays its items
		// out at their max-content sizes, as at the top level; the block
		// fold took its widest item, and "ab cd" wrapped. In a float (shrink
		// to fit) the same, the control.
		cd32in:=`<div style="display:flex;column-gap:20px">`+item("","ab cd")+item("","ef gh")+`</div>`
		check("CD32: a row in a row lays its items out at max-content",tmSorted(`<div style="display:flex">`+cd32in+`</div>`),tmSorted(cd32in))
		check("CD32: a row in a column the same",tmSorted(`<div style="display:flex;flex-direction:column;align-items:flex-start">`+cd32in+`</div>`),tmSorted(cd32in))
		check("CD32: a row in a float the same",tmSorted(`<div style="float:left">`+cd32in+`</div>`),tmSorted(cd32in))
		// And 9.9.1's min-content sizes, which a row that is an item of a
		// 1px row is held at (4.5's automatic minimum): a single-line row's
		// sums its items' (so "cd" stays beside "ab"), a wrapping one's is
		// its widest item's (so "cd" wraps under "ab").
		cd32min:=func(wrap string) string { return tmSorted(`<div style="display:flex;width:1px"><div style="display:flex;column-gap:20px;`+wrap+`">`+item("","ab")+item("","cd")+`</div></div>`) }
		check("CD32: a single-line row's min-content sums its items",cd32min(""),tmSorted(`<div style="display:flex;column-gap:20px">`+item("","ab")+item("","cd")+`</div>`))
		check("CD32: a wrapping row's is its widest item's",cd32min("flex-wrap:wrap"),tmSorted(item("","ab")+item("","cd")))
		// CD36, css-grid-1 6.2 and 11: a grid item's containing block is its
		// grid area, so a flex row in a 1fr column of two grows its `flex:1`
		// item against half the page and "cd" ends where it does in a row
		// 50% wide; it flexed against the whole grid's width. A row in a
		// block in the grid item the same; `space-between` alone was right.
		cd36row:=func(style string) string { return `<div style="display:flex;`+style+`">`+item("","ab")+item("flex:1","")+item("","cd")+`</div>` }
		cd36half:=at(cd36row("width:50%"),2)
		check("CD36: a grid item's flex row grows against its grid area",at(`<div style="display:grid;grid-template-columns:1fr 1fr">`+cd36row("")+`<div></div></div>`,2),cd36half)
		check("CD36: a row in a block in a grid item the same",at(`<div style="display:grid;grid-template-columns:1fr 1fr"><div>`+cd36row("")+`</div><div></div></div>`,2),cd36half)
		cd36sb:=func(style string) string { return `<div style="display:flex;justify-content:space-between;`+style+`">`+item("","ab")+item("","cd")+`</div>` }
		check("CD36: space-between alone was right",at(`<div style="display:grid;grid-template-columns:1fr 1fr">`+cd36sb("")+`<div></div></div>`,2),at(cd36sb("width:50%"),2))
		// CD39, CSS 2.1 8.3.1 and css-break-3 5.2: a margin that does not
		// adjoin an unforced break is kept on every page. The footnote and
		// named-page flow laid each page out with a fresh result arena while
		// the fragment rows ran on from earlier pages, so every margin read
		// nought after the first page: a `page` change puts "ef" 30px under
		// "cd" on the second page as a `break-before: page` does, and a page
		// after a footnote's the same (its last two runs).
		cd39:=func(open string) string { return `<p style="margin:0">ab</p>`+open+`<p style="margin:0">cd</p><p style="margin:30px 0 0">ef</p></div>` }
		cd39ref:=tmAll(cd39(`<div style="break-before:page">`))
		check("CD39: margins after a page-name change are kept",tmAll(cd39(`<div style="page:x">`)),cd39ref)
		lastTwo:=func(body string) string { g:=tm(body); if len(g)<2 { return fmt.Sprint(g) }; return fmt.Sprint(g[len(g)-2:]) }
		check("CD39: and on a page after a footnote",lastTwo(`<p style="margin:0">ab<span style="float:footnote">n</span></p><div style="break-before:page"><p style="margin:0">cd</p><p style="margin:30px 0 0">ef</p></div>`),lastTwo(cd39(`<div style="break-before:page">`)))
		// CD38, HTML 15.3.10: "The table element's cellspacing attribute
		// maps to the pixel length property 'border-spacing' on the
		// element" -- `cellspacing=0` sets the cells as `border-spacing:0`
		// does, `8` as 8px; a negative value fails the rules for parsing
		// non-negative integers and is no hint (the default 2px, the
		// control).
		cd38:=func(attr, style string) string { return tmAll(`<table `+attr+` style="`+style+`"><tr><td>ab</td><td>cd</td></tr><tr><td>ef</td><td>gh</td></tr></table>`) }
		check("CD38: cellspacing 0 is border-spacing 0",cd38(`cellspacing="0"`,""),cd38("","border-spacing:0"))
		check("CD38: cellspacing 8 is 8px",cd38(`cellspacing="8"`,""),cd38("","border-spacing:8px"))
		check("CD38: a negative cellspacing is no hint",cd38(`cellspacing="-3"`,""),cd38("",""))
		// CD40, CSS 2.1 10.6.4 rule 1: an `auto`-height box placed by
		// `bottom` has its content's height and `top` follows -- the
		// content height, not the border box, which already holds the
		// padding: 100px up from the bottom of a 300px block, with 20px of
		// padding over a 20px line, the box's top is 160px down, where
		// `top:160px` puts it. A flex container and a block of blocks
		// both; a block of text (its size cell filled), the control.
		cd40:=func(place, display, inner string) string { return tmAll(`<div style="position:relative;height:300px"><div style="position:absolute;left:0;`+place+`;padding-top:20px;`+display+`">`+inner+`</div></div>`) }
		cd40p:=`<p style="width:auto">ab</p>`
		check("CD40: a flex container placed by bottom counts its padding once",cd40("bottom:100px","display:flex",cd40p),cd40("top:160px","display:flex",cd40p))
		check("CD40: a block of blocks the same",cd40("bottom:100px","",cd40p),cd40("top:160px","",cd40p))
		check("CD40: a block of text was right",cd40("bottom:100px","font:16px A;line-height:20px","ab"),cd40("top:160px","font:16px A;line-height:20px","ab"))
		// CD35, css-grid-1 12.8: `auto` tracks are stretched into the free
		// space only under a `normal` or `stretch` justify-content; under
		// `start` the two columns are their contents' widths and "cd"
		// follows "ab" (14.015625pt), under `end` the two end the page as
		// two flex-end items do.
		// The initial value stretches them, the control.
		cd35:=func(j string) string { return at(`<div style="display:grid;grid-template-columns:auto auto;`+j+`">`+item("","ab")+item("","cd")+`</div>`,2) }
		check("CD35: start does not stretch auto tracks",cd35("justify-content:start"),"14.015625 607.08984375")
		check("CD35: nor end",cd35("justify-content:end"),at(`<div style="display:flex;justify-content:flex-end">`+item("","ab")+item("","cd")+`</div>`,2))
		check("CD35: normal does",fmt.Sprint(cd35("")!=cd35("justify-content:start"),cd35("")==cd35("justify-content:stretch")),"true true")
		// CD31, css-flexbox-1 4 (and css-grid-1 5): `::first-line` and
		// `::first-letter` do not apply to a flex or grid container. Its
		// text is an anonymous item, and the first line's twin span or the
		// letter's span was an item of its own (a 20px gap moved "ab").
		cd31:=func(rule, display string) string { return tmAll(rule+`<div style="display:`+display+`;column-gap:20px">ab<p style="width:auto;margin:0">cd</p></div>`) }
		check("CD31: ::first-line does not apply to a flex container",cd31(`<style>div::first-line{font-size:32px}</style>`,"flex"),cd31("","flex"))
		check("CD31: nor ::first-letter",cd31(`<style>div::first-letter{font-size:32px}</style>`,"flex"),cd31("","flex"))
		check("CD31: nor either to a grid container",cd31(`<style>div::first-line,div::first-letter{font-size:32px}</style>`,"grid"),cd31("","grid"))
		// CD42: a result row is written at its fragment's row. `bl-layout`
		// reads a child's collapsed margins at the child's fragment row in
		// the shared result arena, which ran behind the fragment rows once a
		// layout had pushed fragments with no result (a replaced inline's,
		// `rd-place-atomics`) or none at all (the named-page flow's pages):
		// an inline-block laid out after them lost its children's margins.
		// "cd" is 30px under "ab" in an inline-block after a line with a
		// field in it, as in one after a line without (37.5pt between their
		// baselines); in an absolutely positioned box placed by `bottom` on
		// a named page, as on an ordinary one.
		// (An `@page` rule, which takes the document through the page
		// geometry path, is what lets the arena fall behind.)
		gapOf:=func(body string) string {
			var ys []float64
			for _,p:=range tm(`<style>@page{margin:0}</style>`+body) { if len(ys)==0 || ys[len(ys)-1]!=p[1] { ys=append(ys,p[1]) } }
			if len(ys)<2 { return fmt.Sprint(ys) }
			return fmt.Sprint(ys[len(ys)-2]-ys[len(ys)-1])
		}
		cd42ib:=`<div style="display:inline-block">`+item("margin:0","ab")+item("margin:30px 0 0","cd")+`</div>`
		check("CD42: an inline-block after a replaced inline keeps its children's margins",gapOf(item("","x <input style=\"width:20px;height:10px;margin:0\"> y")+cd42ib),gapOf(item("","x y")+cd42ib))
		cd42abs:=func(page string) string { return `<div style="position:relative;height:300px;`+page+`"><div style="position:absolute;left:0;bottom:40px">`+item("margin:0 0 30px","ab")+item("margin:0","cd")+`</div></div>` }
		check("CD42: and a positioned box's on a named page",gapOf(cd42abs("page:x")),gapOf(cd42abs("")))
		check("CD42: and an inline-block's after a page-name change",gapOf(item("","x")+`<div style="page:x">`+cd42ib+`</div>`),gapOf(item("","x")+`<div style="break-before:page">`+cd42ib+`</div>`))
		// CD43, CSS 2.1 17.4 and 17.6.2: a table's margins are its
		// wrapper's, and in the collapsing model each cell edge has its
		// border's half. The named-page flow restores each page's margins
		// and edges from a copy of the box model taken before the table
		// pass, so after a page-name change the table lost its margins and
		// every collapsed row grew by a border: the rows and the paragraph
		// after the table are where a `break-before: page` puts them.
		cd43:=func(open string) string { return item("","x")+open+`<table style="border-collapse:collapse;margin:30px 0 30px 40px"><tr><td style="border:1px solid">ab</td></tr><tr><td style="border:1px solid">cd</td></tr></table>`+item("","ef")+`</div>` }
		check("CD43: a table after a page-name change keeps its margins and collapsed rows",tmAll(cd43(`<div style="page:x">`)),tmAll(cd43(`<div style="break-before:page">`)))
		// CD44, css-grid-1 11: "Each grid area's width and height are
		// considered definite" for laying out its item, and a stretched item
		// is the area's height -- so a column flex container stretched to its
		// row lays its `flex: 1` item out against it and "e" ends the row
		// where "c" does. `align-self: start` (no stretch) leaves "e" under
		// "d", the control.
		cd44:=func(al string) string { return `<div style="display:grid;grid-template-columns:1fr 1fr"><div style="display:flex;flex-direction:column">`+item("","a")+item("","b")+item("","c")+`</div><div style="display:flex;flex-direction:column;`+al+`">`+item("flex:1","d")+item("","e")+`</div></div>`+item("","z") }
		cd44g:=tm(cd44(""))
		check("CD44: a stretched column flex grid item flexes to its row, and the grid keeps its height",fmt.Sprint(cd44g[4][1]==cd44g[2][1]," ",cd44g[5][1]==cd44g[2][1]-15),"true true")
		check("CD44: one aligned to the start does not",fmt.Sprint(tm(cd44("align-self:start"))[4][1]==tm(cd44("align-self:start"))[0][1]-15),"true")
		// CD45, HTML 15.3.10: "The table element's cellpadding attribute
		// maps to the pixel length properties 'padding-top', 'padding-right',
		// 'padding-bottom', and 'padding-left' of any td and th elements that
		// have corresponding cells in the table": `cellpadding=8` pads the
		// cells as `padding: 8px` does; a cell's own padding wins; a nested
		// table's cells are not its.
		cd45:=func(attr, td, inner string) string { return tmAll(`<table `+attr+` style="border-spacing:0"><tr><td style="`+td+`">ab`+inner+`</td><td style="`+td+`">cd</td></tr></table>`) }
		check("CD45: cellpadding 8 is 8px of padding",cd45(`cellpadding="8"`,"",""),cd45("","padding:8px",""))
		check("CD45: a cell's own padding wins",cd45(`cellpadding="8"`,"padding:2px",""),cd45("","padding:2px",""))
		cd45n:=`<table style="border-spacing:0"><tr><td>ef</td></tr></table>`
		check("CD45: a nested table's cells are not the table's",cd45(`cellpadding="8"`,"",cd45n),cd45("","padding:8px",cd45n))
		// CD46, CSS 2.1 9.2.1.1: an anonymous box inherits only the
		// inheritable properties, and `vertical-align` is not one. The block
		// that wraps a cell's text beside a block child took the cell's
		// `middle` (HTML's `td { vertical-align: inherit }` under a row
		// group's `middle`), so its line grew and the text moved down; a
		// block's own `vertical-align` the same. A span around the text, the
		// control (its own `vertical-align` is `baseline`).
		cd46:=func(open, text, close string) string { return tmAll(open+text+item("margin:0","cd")+close+item("","z")) }
		cd46td:=`<table style="border-spacing:0"><tr><td style="padding:0">`
		check("CD46: a cell's anonymous block is baseline-aligned",cd46(cd46td,"ab",`</td></tr></table>`),cd46(cd46td,"<span>ab</span>",`</td></tr></table>`))
		check("CD46: and a block's",cd46(`<div style="vertical-align:10px">`,"ab",`</div>`),cd46(`<div>`,"ab",`</div>`))
		check("CD46: a span's own vertical-align still moves it",fmt.Sprint(cd46(`<div>`,`<span style="vertical-align:10px">ab</span>`,`</div>`)!=cd46(`<div>`,"ab",`</div>`)),"true")
		// CD28, CSS 2.1 10.8: an atomic inline lays its contents out in an
		// inline formatting context of its own, whose root inline box is its
		// strut, so a form control's value -- a text box that is the
		// control's own child -- takes the control's line, not that of the
		// inline-block around it. In a 40px line-height inline-block the
		// value was set on a 40px line, 11px higher than a top-level
		// select's (the D1247 replaced-in-atomic case, 2.55px there). Every
		// box is top-aligned in a line-height:0 div, so the three readings
		// are one; an input's and a button's value the same.
		cd28:=func(lh, control string) string {
			wrap:=control
			if lh!="" { wrap=`<span style="display:inline-block;vertical-align:top;line-height:`+lh+`">`+control+`</span>` }
			return at(`<div style="line-height:0">`+wrap+`</div>`,0)
		}
		cd28sel:=`<select style="font:16px A;vertical-align:top;margin:0;height:30px"><option>ab</option></select>`
		cd28in:=`<input value="ab" style="font:16px A;vertical-align:top;margin:0;height:30px">`
		cd28btn:=`<button style="font:16px A;vertical-align:top;margin:0;height:30px">ab</button>`
		check("CD28: a select's value in an inline-block is where a top-level select's is",cd28("40px",cd28sel)+" / "+cd28("10px",cd28sel),cd28("",cd28sel)+" / "+cd28("",cd28sel))
		check("CD28: and an input's and a button's",cd28("40px",cd28in)+" / "+cd28("40px",cd28btn),cd28("",cd28in)+" / "+cd28("",cd28btn))
		// CD23, HTML 15.5.15: a drop-down box is as wide as its widest
		// option, whichever is selected, and its value is not cut by the
		// room its arrow takes (fl-text-inset, 4px): the "z" after a select
		// of "ab" and "abcdef" is where it is after a select of "abcdef"
		// alone, an optgroup's options count, and the inset is inside the
		// widget's width (with `appearance:none`, which has no arrow, the
		// "z" is 3pt to the left). A specified width still wins.
		cd23:=func(opts, style string, z int) float64 {
			v,_:=strconv.ParseFloat(strings.Fields(at(`<p style="width:auto"><select style="font:16px A;`+style+`">`+opts+`</select>z</p>`,z))[0],64); return v
		}
		cd23wide:=cd23(`<option>abcdef</option>`,"",6)
		check("CD23: a select is as wide as its widest option",fmt.Sprint(cd23(`<option>ab</option><option>abcdef</option>`,"",2)," ",cd23(`<option>abcdef</option><option selected>ab</option>`,"",2)," ",cd23(`<option>ab</option><optgroup label=g><option>abcdef</option></optgroup>`,"",2)),fmt.Sprint(cd23wide," ",cd23wide," ",cd23wide))
		check("CD23: its arrow's room is inside its width",fmt.Sprint(cd23wide-cd23(`<option>abcdef</option>`,"appearance:none",6)),"3")
		check("CD23: a specified width still wins",fmt.Sprint(cd23(`<option>ab</option><option>abcdef</option>`,"width:40px",2)),fmt.Sprint(cd23(`<option>ab</option>`,"width:40px",2)))
		check("and stretch makes an item as tall as its line",
			fillH(`<div style="display:flex">`+item("background-color:#00ff00", "ab")+item("line-height:60px", "cd")+`</div>`)+" / "+
				fillH(`<div style="display:flex">`+item("background-color:#00ff00;align-self:flex-start", "ab")+item("line-height:60px", "cd")+`</div>`)+" / "+
				fillH(`<div style="display:flex">`+item("background-color:#00ff00;height:30px", "ab")+item("line-height:60px", "cd")+`</div>`)+" / "+
				fillH(`<div style="display:flex">`+item("background-color:#00ff00;margin-top:10px", "ab")+item("line-height:60px", "cd")+`</div>`),
			"45 / 15 / 22.5 / 37.5")
		// AND `baseline` ALIGNS THE ITEMS' FIRST BASELINES (D968): beside a
		// 60px line, a 20px item's glyph sits on the tall one's baseline --
		// where `flex-start` leaves it at the top.
		bl := func(al string) string {
			body := `<div style="display:flex;align-items:` + al + `">` + item("line-height:60px", "ab") + item("", "cd") + `</div>`
			return string(dtDoc(body))
		}
		baseY := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`)
		ysOf := func(t string) []string {
			var out []string
			for _, m := range baseY.FindAllStringSubmatch(t, -1) {
				out = append(out, m[1])
			}
			return out
		}
		got = "?"
		if b, f := ysOf(bl("baseline")), ysOf(bl("flex-start")); len(b) == 4 && len(f) == 4 {
			got = fmt.Sprint(b[0] == b[2], f[0] == f[2], b[0] == f[0])
		}
		// AND THE TALL ONE STAYS WHERE IT WAS: its ascent is the line's, so
		// the shorter item moves down to it and not the other way round.
		check("align-items: baseline puts the items on one baseline", got, "true false true")
		// AND THE OTHER THREE DIRECTIONS (D948): `row-reverse` puts the first
		// item at the right-hand edge; a `column` stacks, `align-items:
		// center` centres it across the 478.125pt line, `row-gap` goes
		// between, `justify-content: flex-end` drops it to the foot of a
		// 100px column, and `column-reverse` puts the first item last.
		col := func(style string) string {
			return `<div style="display:flex;` + style + `">` + item("", "ab") + item("", "cd") + `</div>`
		}
		check("row-reverse starts at the right",
			at(col("flex-direction:row-reverse"), 0)+" / "+at(col("flex-direction:row-reverse"), 2),
			"464.109375 607.08984375 / 450.09375 607.08984375")
		check("a column stacks, and aligns across",
			at(col("flex-direction:column"), 2)+" / "+at(col("flex-direction:column;align-items:center"), 2)+" / "+
				at(col("flex-direction:column;row-gap:20px"), 2)+" / "+at(col("flex-direction:column-reverse"), 2),
			"0 592.08984375 / 232.0546875 592.08984375 / 0 577.08984375 / 0 607.08984375")
		check("and justify-content moves a column with a height",
			at(`<div style="display:flex;flex-direction:column;height:100px;justify-content:flex-end">`+item("", "ab")+`</div>`, 0),
			"0 547.08984375")
		// AND A COLUMN'S ITEMS FLEX (D961), §9.7 over heights: in a 100px
		// column, `flex-grow: 1` takes the 80px the other 20px item leaves
		// (60pt of green); `flex: 1` on both makes two 50px items, so the
		// second starts 50px down; a 20px row-gap leaves 80px, two 40px items
		// and the second at 60px; and a `max-height` stops the growth.
		fcol := func(style string, items ...string) string {
			out := `<div style="display:flex;flex-direction:column;` + style + `">`
			for i, st := range items {
				out += item(st, []string{"ab", "cd"}[i])
			}
			return out + `</div>`
		}
		check("a column's items grow into its height",
			fillH(fcol("height:100px", "flex-grow:1;background-color:#00ff00", ""))+" / "+
				at(fcol("height:100px", "flex:1", "flex:1"), 2)+" / "+
				at(fcol("height:100px;row-gap:20px", "flex:1", "flex:1"), 2)+" / "+
				fillH(fcol("height:100px", "flex-grow:1;max-height:40px;background-color:#00ff00", "")),
			"60 / 0 569.58984375 / 0 562.08984375 / 30")
		// AND EACH ITEM GETS ITS OWN ANSWER, borders and padding counted: a
		// 20px item with 10px of padding is 40px of the 100px, so the second
		// item grows to 60px (45pt of green) -- and with no padding, to 80px.
		check("and each item's size is its own, padding counted",
			fillH(fcol("height:100px", "padding:10px 0", "flex-grow:1;background-color:#00ff00"))+" / "+
				fillH(fcol("height:100px", "", "flex-grow:1;background-color:#00ff00")),
			"45 / 60")
		// AND A PERCENTAGE `flex-basis` IS THE CONTAINER'S (D962): 30% of a
		// 100px row puts the second item 30px = 22.5pt along; 40% of a 100px
		// column is 30pt of green; and in a column with no height of its own
		// the percentage has nothing to be of and is the content, 15pt.
		check("a percentage flex-basis is of the container's main size",
			at(`<div style="display:flex;width:100px">`+item("flex:0 0 30%", "ab")+item("flex:none", "cd")+`</div>`, 2)+" / "+
				fillH(fcol("height:100px", "flex:0 0 40%;background-color:#00ff00"))+" / "+
				fillH(fcol("", "flex:0 0 40%;background-color:#00ff00")),
			"22.5 607.08984375 / 30 / 15")
		// AND A COLUMN WITH `flex-wrap` WRAPS (D972): two 20px items fill a
		// 50px column, so the third starts a second line at the top, as far
		// across as the first line is wide -- 14.015625pt, its widest item --
		// and a 10px column gap more with one; without `wrap` it stays below.
		wcol := func(style string) string {
			out := `<div style="display:flex;flex-direction:column;height:50px;` + style + `">`
			for _, t := range []string{"ab", "cd", "ef"} {
				out += item("", t)
			}
			return at(out+`</div>`, 4)
		}
		check("a wrapping column starts a new line across",
			wcol("flex-wrap:wrap")+" / "+wcol("flex-wrap:wrap;column-gap:10px")+" / "+wcol(""),
			"14.015625 607.08984375 / 21.515625 607.08984375 / 0 577.08984375")
		// AND A STRETCHED ITEM IS AS WIDE AS ITS LINE, not the container: a
		// one-letter item beside a six-letter one is drawn as wide as it.
		{
			pdf := string(dtDoc(`<div style="display:flex;flex-direction:column;flex-wrap:wrap;height:50px">` +
				item("background-color:#00ff00", "a") + item("background-color:#0000ff", "abcdef") + item("", "x") + `</div>`))
			var ws []float64
			for _, m := range regexp.MustCompile(`([0-9.]+) [0-9.]+ m\n([0-9.]+) [0-9.]+ l`).FindAllStringSubmatch(pdf, -1) {
				a, _ := strconv.ParseFloat(m[1], 64)
				b, _ := strconv.ParseFloat(m[2], 64)
				ws = append(ws, b-a)
			}
			got := fmt.Sprint(ws)
			if len(ws) == 2 {
				got = fmt.Sprint(ws[0] == ws[1], ws[0] < 100)
			}
			check("and a stretched item in it is its line's width", got, "true true")
		}
		// AND SHRINK BELOW IT: two 40px items in a 30px column each give up
		// half of the 50px they overflow by, so the second starts 15px down;
		// but an item of `auto` height cannot shrink below its content (§4.5's
		// automatic minimum), so two 20px lines in 30px stay 20px each.
		check("and shrink, but not below their content",
			at(fcol("height:30px", "height:40px", "height:40px"), 2)+" / "+
				at(fcol("height:30px", "", ""), 2),
			"0 595.83984375 / 0 592.08984375")
		// AND A `flex-basis` IS A HEIGHT in a column, even one with no height
		// of its own: 50px of green, 37.5pt.
		check("and a flex-basis is the item's height",
			fillH(fcol("", "flex-basis:50px;background-color:#00ff00")), "37.5")
		// AND `flex-wrap` BREAKS THE ITEMS INTO LINES (D949): in 100px, two
		// 60px items and a 30px one are a line of one and a line of two;
		// `row-gap` goes between the lines, `wrap-reverse` stacks them from
		// the foot, and 45px + 10px of gap + 45px fits on ONE line exactly.
		box := func(style string, widths ...string) string {
			out := `<div style="display:flex;width:100px;` + style + `">`
			for i, w := range widths {
				out += `<p style="width:` + w + `">` + []string{"ab", "cd", "ef"}[i] + `</p>`
			}
			return out + `</div>`
		}
		check("flex-wrap breaks the items into lines",
			at(box("flex-wrap:wrap", "60px", "60px", "30px"), 2)+" / "+at(box("flex-wrap:wrap", "60px", "60px", "30px"), 4),
			"0 592.08984375 / 45 592.08984375")
		check("and the lines take row-gap, wrap-reverse, and column-gap in the fit",
			at(box("flex-wrap:wrap;row-gap:20px", "60px", "60px"), 2)+" / "+
				at(box("flex-wrap:wrap-reverse", "60px", "60px"), 0)+" / "+
				at(box("flex-wrap:wrap;column-gap:10px", "45px", "45px"), 2)+" / "+
				at(box("flex-wrap:wrap;column-gap:10px", "30px", "30px", "30px"), 4),
			"0 577.08984375 / 0 592.08984375 / 41.25 607.08984375 / 0 592.08984375")
		// AND `align-content` SHARES A HEIGHT AMONG THE LINES (D960): two 20px
		// lines in 100px leave 60px. `stretch`, the initial value, makes each
		// line 50px so the second starts 50px down; `flex-start` keeps it at
		// 20px; `flex-end` at 80px; `center` at 50px (30px above both);
		// `space-between` at 80px; `space-evenly` at 20 + 20 + 20 = 60px; and
		// `space-around` at 15 + 20 + 30 = 65px.
		second := func(ac string) string {
			return at(box("flex-wrap:wrap;height:100px;align-content:"+ac, "60px", "60px"), 2)
		}
		check("align-content shares a container's height among its lines",
			second("normal")+" / "+second("flex-start")+" / "+second("flex-end")+" / "+
				second("center")+" / "+second("space-between")+" / "+second("space-evenly")+" / "+
				second("space-around"),
			"0 569.58984375 / 0 592.08984375 / 0 547.08984375 / 0 569.58984375 / "+
				"0 547.08984375 / 0 562.08984375 / 0 558.33984375")
		// AND THE GAP BETWEEN THE LINES IS NOT SLACK: two 20px lines and a
		// 20px row-gap leave 40px of 100px, so `flex-end` puts the second
		// line at 40 + 20 + 20 = 80px down.
		check("and the row-gap is not shared out",
			at(box("flex-wrap:wrap;row-gap:20px;height:100px;align-content:flex-end", "60px", "60px"), 2),
			"0 547.08984375")
		check("and the first line moves too",
			at(box("flex-wrap:wrap;height:100px;align-content:flex-end", "60px", "60px"), 0)+" / "+
				at(box("flex-wrap:wrap;height:100px;align-content:space-evenly", "60px", "60px"), 0),
			"0 562.08984375 / 0 592.08984375")
		// A STRETCHED LINE STRETCHES ITS ITEMS: a green item in the first of
		// two 50px lines is 50px tall, 37.5pt.
		check("and a stretched line stretches its items",
			fillH(`<div style="display:flex;flex-wrap:wrap;width:100px;height:100px">`+
				`<p style="width:60px;background-color:#00ff00">ab</p><p style="width:60px">cd</p></div>`),
			"37.5")
		// AND A CONTAINER WITH A HEIGHT IS ITS LINE'S HEIGHT, §9.4 step 8: a
		// `flex-end` item in a 100px container sits 80px down, 60pt.
		check("and a container's own height is its line's",
			at(`<div style="display:flex;height:100px">`+item("align-self:flex-end", "ab")+`</div>`, 0),
			"0 547.08984375")
		// AND `flex-grow` IS A FACTOR: 1 and 3 split the free space a quarter
		// to three quarters, so of two items of the same text the second
		// starts a quarter of the free space past the first's own width.
		check("and flex-grow divides the free space by its factors",
			at(`<div style="display:flex">`+item("flex-grow:1", "ab")+item("flex-grow:3", "ab")+`</div>`, 2),
			fmt.Sprint(14.015625+(478.125-2*14.015625)/4, " 607.08984375"))
		// `justify-content: flex-end` PACKS TO THE END of a 400px container.
		check("and justify-content packs the line",
			at(`<div style="display:flex;justify-content:flex-end;width:400px">`+item("", "ab")+`</div>`, 0),
			"285.984375 607.08984375")
		// AND A FLEX ROW INSIDE A FLEX ITEM IS SIZED AGAINST THAT ITEM (D970):
		// a `flex: 1` item beside a 200px one is 200px of a 400px row, so its
		// own two `flex: 1` items are 100px each and the second starts at
		// 75pt -- where it read the item's width from before the outer row
		// was resolved.
		check("a flex row inside a flex item shares the item's width",
			at(`<div style="display:flex;width:400px"><div style="display:flex;flex:1">`+
				item("flex:1", "ab")+item("flex:1", "cd")+`</div><p style="width:200px">ef</p></div>`, 2),
			"75 607.08984375")
		// AND `space-evenly` IS ITS OWN (D964), not `space-around`: two 14pt
		// items in 300pt leave 271.96875pt, a third of it before the first.
		check("and space-evenly spaces the ends like the gaps",
			at(`<div style="display:flex;justify-content:space-evenly;width:400px">`+item("", "ab")+item("", "cd")+`</div>`, 0),
			"90.65625 607.08984375")
		// `column-gap` GOES BETWEEN: a 100px item, 20px, then the next.
		check("and column-gap goes between items",
			at(`<div style="display:flex;column-gap:20px"><p style="width:100px">ab</p>`+item("", "cd")+`</div>`, 2),
			"90 607.08984375")
		// AND `align-self: flex-end` SITS AT THE LINE'S FOOT: beside a 60px
		// item, a 20px one is 40px further down -- 30pt -- where `flex-start`
		// would put it level with the top, and `align-items: center` halfway.
		tall := item("line-height:60px", "ab")
		check("and align-self places an item across the line",
			at(`<div style="display:flex">`+tall+item("align-self:flex-end", "cd")+`</div>`, 2)+" / "+
				at(`<div style="display:flex">`+tall+item("align-self:flex-start", "cd")+`</div>`, 2)+" / "+
				at(`<div style="display:flex;align-items:center">`+tall+item("", "cd")+`</div>`, 2),
			"14.015625 577.08984375 / 14.015625 607.08984375 / 14.015625 592.08984375")
	}
	// AND A GRID IS LAID OUT AS ONE (D951): `display: grid` stacked its
	// items like a block. Its items are placed into columns sized by §12 and
	// rows as tall as what is in them.
	{
		gat := func(body string, i int) string {
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1)
			if i >= len(m) {
				return fmt.Sprint(len(m), " glyphs")
			}
			return string(m[i][1]) + " " + string(m[i][2])
		}
		p := func(style, text string) string {
			return `<p style="width:auto;` + style + `">` + text + `</p>`
		}
		g := func(style string, items ...string) string {
			return `<div style="display:grid;` + style + `">` + strings.Join(items, "") + `</div>`
		}
		two := g("grid-template-columns:100px 1fr", p("", "ab"), p("", "cd"), p("", "ef")) + `<p>z</p>`
		check("a grid puts its items in columns and rows",
			gat(two, 2)+" / "+gat(two, 4)+" / "+gat(two, 6),
			"75 607.08984375 / 0 592.08984375 / 0 577.08984375")
		three := g("grid-template-columns:1fr 1fr 1fr;column-gap:20px;row-gap:10px",
			p("", "ab"), p("", "cd"), p("", "ef"), p("", "gh"))
		check("and shares 1fr columns after the gaps, with row-gap between rows",
			gat(three, 2)+" / "+gat(three, 6),
			"164.3671875 607.08984375 / 0 584.58984375")
		placed := g("grid-template-columns:repeat(2, 50px)", p("grid-column:2", "ab"), p("grid-column:1 / span 2", "cd"))
		check("and places by grid-column",
			gat(placed, 0)+" / "+gat(placed, 2),
			"37.5 607.08984375 / 0 592.08984375")
		// AND AN IMPLICIT TRACK IS `grid-auto-rows` / `grid-auto-columns`
		// (D975): with no template rows, each row is 40px, so the second item
		// is 40px down; and two implicit 50px columns put the second item
		// 37.5pt along, where two `auto` ones would share the whole width.
		check("grid-auto-rows and grid-auto-columns size the implicit tracks",
			gat(g("grid-template-columns:100px;grid-auto-rows:40px", p("", "ab"), p("", "cd")), 2)+" / "+
				gat(g("grid-auto-columns:50px", p("grid-column:1", "ab"), p("grid-column:2", "cd")), 2),
			"0 577.08984375 / 37.5 607.08984375")
		// AND IT FOLLOWS THE EXPLICIT ROWS: a 10px first row, then 40px
		// implicit ones, puts the third item 10 + 40 = 50px down.
		check("and an implicit row follows the explicit ones",
			gat(g("grid-template-columns:100px;grid-template-rows:10px;grid-auto-rows:40px",
				p("", "ab"), p("", "cd"), p("", "ef")), 4),
			"0 569.58984375")
		// AND `grid-auto-flow: column` FILLS COLUMNS FIRST (D974): with two
		// 20px rows, the first two items go down the first column and the third
		// starts the second, at the top. The two auto columns keep their
		// content widths -- 14.015625pt for `ab`/`cd`, 10.6875pt for `ef` --
		// and share the rest equally (§12.8), so the second starts at
		// 14.015625 + (478.125 - 24.703125) / 2.
		cflow := g("grid-template-rows:20px 20px;grid-auto-flow:column", p("", "ab"), p("", "cd"), p("", "ef"))
		check("grid-auto-flow: column fills a column before the next",
			gat(cflow, 2)+" / "+gat(cflow, 4),
			"0 592.08984375 / 240.7265625 607.08984375")
		// AND `grid-template-rows` SIZES THE ROWS (D973): a 50px first row puts
		// the second item 50px down; two `1fr` rows halve a 100px grid; 30% of
		// it is 30px; and a 10px row is 10px however tall its text is.
		rowsAt := func(style string) string {
			return gat(g("grid-template-columns:100px;"+style, p("", "ab"), p("", "cd")), 2)
		}
		check("grid-template-rows sizes a grid's rows",
			rowsAt("grid-template-rows:50px auto")+" / "+rowsAt("height:100px;grid-template-rows:1fr 1fr")+" / "+
				rowsAt("height:100px;grid-template-rows:30% auto")+" / "+rowsAt("grid-template-rows:10px auto"),
			"0 569.58984375 / 0 569.58984375 / 0 584.58984375 / 0 599.58984375")
		// AND `dense` BACK-FILLS (D969): in two 100px columns, an item that
		// spans both cannot follow the first item on its row and goes to the
		// next, leaving a hole; sparse placement puts the third item after
		// it, on row three, and `dense` puts it in the hole at row one.
		flow := func(v string) string {
			return gat(g("grid-template-columns:100px 100px;grid-auto-flow:"+v,
				p("", "ab"), p("grid-column:span 2", "cd"), p("", "ef")), 4)
		}
		check("grid-auto-flow: dense fills the holes",
			flow("row")+" / "+flow("dense")+" / "+flow("row dense"),
			"0 577.08984375 / 75 607.08984375 / 75 607.08984375")
		// AND AN ITEM THAT DOES NOT STRETCH IS ITS OWN SIZE, MOVED IN ITS AREA
		// (D963): `ab` is 14.015625pt wide, so `justify-self: end` in a 100px
		// (75pt) column starts it at 60.984375pt and `center` at 30.4921875,
		// and `justify-items` on the grid says the same for every item; beside
		// a 60px item, `align-self: end` puts a 20px one 40px down and `center`
		// 20px down.
		js := func(item, grid string) string {
			return gat(g("grid-template-columns:100px;"+grid, p(item, "ab")), 0)
		}
		check("justify-self moves a grid item across its area",
			js("justify-self:end", "")+" / "+js("justify-self:center", "")+" / "+js("", "justify-items:center")+" / "+js("", ""),
			"60.984375 607.08984375 / 30.4921875 607.08984375 / 30.4921875 607.08984375 / 0 607.08984375")
		// AND `fit-content` IS CAPPED BY THE AREA: text wider than 100px wraps
		// to it, so a centred item has no space to move into.
		check("and an item wider than its area fills it",
			gat(g("grid-template-columns:100px", p("justify-self:center", "ab cd ef gh ij kl mn op qr st")), 0),
			"0 607.08984375")
		// AND NO NARROWER THAN ITS LONGEST WORD: in a 20px column an
		// end-aligned item a word wide is wider than the area, so its end is
		// the area's and its start is before the column's -- a negative x.
		check("and an item is never narrower than its min-content",
			fmt.Sprint(strings.HasPrefix(string(regexp.MustCompile(`1 0 0 1 (-?[0-9.]+) [0-9.]+ Tm`).FindSubmatch(
				dtDoc(g("grid-template-columns:20px", p("justify-self:end", "abcdefgh"))))[1]), "-")),
			"true")
		// AND THE TRACKS THEMSELVES MOVE (D964): two 100px columns leave
		// 437.5px of a 637.5px grid, so `center` starts the first at 218.75px
		// (164.0625pt) and the second 75pt on; `space-between` puts the second
		// at the far edge; `end` starts the first at 437.5px. In a 100px-tall
		// grid one auto row of 20px stretches to fill it -- 75pt of green --
		// or sits 40px down for `center` and 80px for `end`.
		jc := func(v string, i int) string {
			return gat(g("grid-template-columns:100px 100px;justify-content:"+v, p("", "ab"), p("", "cd")), i)
		}
		check("justify-content moves a grid's tracks",
			jc("center", 0)+" / "+jc("center", 2)+" / "+jc("space-between", 2)+" / "+jc("end", 0),
			"164.0625 607.08984375 / 239.0625 607.08984375 / 403.125 607.08984375 / 328.125 607.08984375")
		ac := func(v string) string {
			return gat(g("height:100px;align-content:"+v, p("", "ab")), 0)
		}
		// AND A ROW GAP IS NOT SLACK: two 20px rows and a 20px gap leave
		// 40px of 100px, so `end` puts the second row 80px down.
		check("and the row-gap is not shared out",
			gat(g("height:100px;row-gap:20px;align-content:end", p("", "ab"), p("", "cd")), 2),
			"0 547.08984375")
		check("and align-content its rows",
			func() string {
				m := regexp.MustCompile(`[0-9.]+ ([0-9.]+) m\n[0-9.]+ [0-9.]+ l\n[0-9.]+ ([0-9.]+) l`).FindStringSubmatch(
					string(dtDoc(g("height:100px", p("background-color:#00ff00", "ab")))))
				if m == nil {
					return "no fill"
				}
				a, _ := strconv.ParseFloat(m[1], 64)
				b, _ := strconv.ParseFloat(m[2], 64)
				return fmt.Sprint(a - b)
			}()+" / "+ac("center")+" / "+ac("end"),
			"75 / 0 577.08984375 / 0 547.08984375")
		check("and align-self down it",
			gat(g("grid-template-columns:auto auto", p("line-height:60px", "ab"), p("align-self:end", "cd")), 2)+" / "+
				gat(g("grid-template-columns:auto auto", p("line-height:60px", "ab"), p("align-self:center", "cd")), 2),
			"239.0625 577.08984375 / 239.0625 592.08984375")
		// AN ITEM IS AS TALL AS ITS ROW, `align-self: normal` stretching it:
		// beside a 60px item a 20px one's background is 45pt tall.
		bg := string(dtDoc(g("grid-template-columns:auto auto", p("line-height:60px", "ab"), p("background-color:#00ff00", "cd"))))
		fill := regexp.MustCompile(`[0-9.]+ ([0-9.]+) m\n[0-9.]+ [0-9.]+ l\n[0-9.]+ ([0-9.]+) l`).FindStringSubmatch(bg)
		got := "no fill"
		if fill != nil {
			a, _ := strconv.ParseFloat(fill[1], 64)
			b, _ := strconv.ParseFloat(fill[2], 64)
			got = fmt.Sprint(a - b)
		}
		check("and an item is stretched to its row", got, "45")
		// AND A SPAN IS HONOURED IN BOTH AXES: a 60px item spanning two rows
		// of 20px items makes the grid 60px tall, so the paragraph after it
		// starts 45pt down, not 30pt; and a background spanning two 100px
		// columns is 150pt wide.
		rowspan := g("grid-template-columns:auto auto", p("grid-row:span 2;line-height:60px", "ab"),
			p("", "cd"), p("", "ef")) + `<p>z</p>`
		check("and a row span grows its last row to fit",
			gat(rowspan, 6), "0 562.08984375")
		wide := string(dtDoc(g("grid-template-columns:100px 100px", p("grid-column:span 2;background-color:#00ff00", "ab"))))
		span := regexp.MustCompile(`([0-9.]+) [0-9.]+ m\n([0-9.]+) [0-9.]+ l`).FindStringSubmatch(wide)
		got = "no fill"
		if span != nil {
			a, _ := strconv.ParseFloat(span[1], 64)
			b, _ := strconv.ParseFloat(span[2], 64)
			got = fmt.Sprint(b - a)
		}
		check("and a column span is as wide as its columns", got, "150")
		// AND A NEGATIVE LINE NUMBER COUNTS FROM THE EXPLICIT GRID'S END
		// EDGE (D990, css-grid-2 §8.3): on a three-column grid there are
		// four lines, 1 through 4, and -1 is the SAME line as 4, -2 the
		// same as 3, and so on -- so `grid-column:-2 / -1` lands an item in
		// the last column exactly as the literal `grid-column:3 / 4` does.
		// A BARE `grid-column:-1` is the well-known grid trap, kept honest
		// here rather than smoothed over: with no end it is `start:-1,
		// end:auto`, which is line 4 (the explicit end) plus a span of one
		// FORWARD -- a new, fourth, IMPLICIT column, the same place the
		// literal `grid-column:4` lands and not the third, explicit one.
		neg := g("grid-template-columns:repeat(3, 50px)", p("", "ab"), p("grid-column:-2 / -1", "cd"))
		pos := g("grid-template-columns:repeat(3, 50px)", p("", "ab"), p("grid-column:3 / 4", "cd"))
		check("grid-column:-2 / -1 lands in the last column, as 3 / 4 does",
			gat(neg, 2), gat(pos, 2))
		negbare := g("grid-template-columns:repeat(3, 50px)", p("", "ab"), p("grid-column:-1", "cd"))
		posbare := g("grid-template-columns:repeat(3, 50px)", p("", "ab"), p("grid-column:4", "cd"))
		check("and a bare grid-column:-1 lands where 4 does, not where 3 does",
			gat(negbare, 2), gat(posbare, 2))
		negspan := g("grid-template-columns:repeat(3, 50px)", p("", "ab"), p("grid-column:span 2 / -1", "cd"))
		posspan := g("grid-template-columns:repeat(3, 50px)", p("", "ab"), p("grid-column:2 / 4", "cd"))
		check("and span 2 / -1 lands where 2 / 4 does",
			gat(negspan, 2), gat(posspan, 2))
		// AND A LINE CAN BE PLACED BY NAME (D991, css-grid-2 §8.3): `[a]
		// 50px [b] 50px [c] 50px [d]` names lines 1 to 4, so `b / d` is
		// `2 / 4` -- centred in its area, so the span shows as well as the
		// start; a bare `c` is line 3; `2 x` is the second line called `x`,
		// which `repeat()` names each time; and `a / span c` stops at the
		// first `c`, `1 / 3`.
		named := func(cols, place string) string {
			return gat(g("grid-template-columns:"+cols, p("", "ab"), p("justify-self:center;grid-column:"+place, "cd")), 2)
		}
		abcd := "[a] 50px [b] 50px [c] 50px [d]"
		check("grid-column: b / d places by line name, as 2 / 4 does",
			named(abcd, "b / d")+" / "+named(abcd, "c")+" / "+named("repeat(3, [x] 50px)", "2 x")+" / "+named(abcd, "a / span c"),
			named(abcd, "2 / 4")+" / "+named(abcd, "3")+" / "+named(abcd, "2")+" / "+named(abcd, "1 / 3"))
		// AND A NAME THERE ARE NOT ENOUGH OF RUNS INTO THE IMPLICIT LINES,
		// all of which §8.3 says have it: `2 d` is one past the explicit end,
		// line 5, where the literal `5` lands.
		check("and a name there are too few of runs into the implicit lines",
			named(abcd, "2 d"), named(abcd, "5"))
		// AND AN AREA IS FOUR NAMED LINES (D992, css-grid-2 §7.3):
		// `"a b" "c c"` gives `c` the lines `c-start`/`c-end` on both axes, so
		// `grid-area:c` is row 2 across both columns -- centred, so the span
		// shows -- exactly where the literal `2 / 1 / 3 / 3` puts it, and `b`
		// is row 1, column 2 -- beside a 60px item in row 1, so a wrong row
		// shows as a wrong height. The strings also SIZE THE EXPLICIT GRID (§7.1):
		// with no template columns, `"a b"` makes two explicit 100px
		// `grid-auto-columns` tracks, so `-2 / -1` is the second one.
		areas := func(place string) string {
			return gat(g(`grid-template-columns:100px 100px;grid-template-areas:'a b' 'c c'`,
				p("grid-area:1 / 1;line-height:60px", "ab"),
				p("justify-self:center;grid-area:"+place, "cd")), 2)
		}
		check("grid-area: c places an item in its named area",
			areas("c")+" / "+areas("b"), areas("2 / 1 / 3 / 3")+" / "+areas("1 / 2 / 2 / 3"))
		// AND `repeat(auto-fill, 100px)` REPEATS AS MANY TIMES AS FIT (D993,
		// css-grid-2 §7.2.3.2): the content box is 637.5px, so six columns --
		// the sixth item at 500px (375pt), the seventh on the next row -- and
		// with a 20px gap only five fit, (637.5 + 20) / 120.
		seven := []string{p("", "ab"), p("", "ab"), p("", "ab"), p("", "ab"), p("", "ab"), p("", "ab"), p("", "ab")}
		afill := g("grid-template-columns:repeat(auto-fill, 100px)", seven...)
		gapped := g("grid-template-columns:repeat(auto-fill, 100px);column-gap:20px", seven...)
		check("repeat(auto-fill) fits as many columns as the width holds",
			gat(afill, 10)+" / "+gat(afill, 12)+" / "+gat(gapped, 8)+" / "+gat(gapped, 10),
			"375 607.08984375 / 0 592.08984375 / 360 607.08984375 / 0 592.08984375")
		// AND `auto-fit` COLLAPSES THE EMPTY ONES: two items in six fitted
		// columns centre as two 100px columns do (218.75px in, 164.0625pt),
		// where `auto-fill` keeps all six and leaves 37.5px to centre in.
		fitc := func(kind string, i int) string {
			return gat(g("grid-template-columns:repeat("+kind+", 100px);justify-content:center", p("", "ab"), p("", "cd")), i)
		}
		check("and auto-fit collapses its empty columns before justify-content",
			fitc("auto-fit", 0)+" / "+fitc("auto-fit", 2)+" / "+fitc("auto-fill", 0),
			"164.0625 607.08984375 / 239.0625 607.08984375 / 14.0625 607.08984375")
		// AND `auto-fit` COLLAPSES EMPTY ROWS TOO, GUTTERS WITH THEM
		// (D994, css-grid-2 §7.2.3.2): the row-axis twin of the columns
		// above, with a `row-gap` so a collapsed row's own gutter is in
		// the count -- a 637.5px height fits five 100px rows at a 20px
		// gap, and two items in them centre as two 100px rows one 20px
		// gap apart do (208.75px down, 328.75px down for the second),
		// where `auto-fill` keeps all five and leaves 36.25px to centre
		// in (28.75px down).
		fitr := func(kind string, i int) string {
			return gat(g("height:637.5px;row-gap:20px;grid-template-rows:repeat("+kind+", 100px);align-content:center", p("", "ab"), p("", "cd")), i)
		}
		check("and auto-fit collapses its empty rows, gutters too, before align-content",
			fitr("auto-fit", 0)+" / "+fitr("auto-fit", 2)+" / "+fitr("auto-fill", 0),
			"0 450.52734375 / 0 360.52734375 / 0 585.52734375")
		// AND A DEFINITE `max-`/`min-height` FIXES THE AUTO-REPEAT COUNT
		// TOO (D995, css-grid-2 §7.2.3.2) where the height itself is not
		// definite: a 420px `max-height` makes four 100px rows -- the
		// fifth item, with no row of its own left, is the first IMPLICIT
		// one, at 400px (300pt); and with no max, a 250px `min-height`
		// counts the OTHER way, the smallest number that REACHES it
		// rather than the largest that fits -- three repeats cost 300px,
		// over the 250px minimum, so the fourth item is implicit at
		// 300px (225pt), where the floor's answer, two repeats short of
		// the minimum, would have put it at 200px.
		five := []string{p("", "ab"), p("", "cd"), p("", "ef"), p("", "gh"), p("", "ij")}
		four := []string{p("", "ab"), p("", "cd"), p("", "ef"), p("", "gh")}
		check("and a definite max-height fixes the count where the height is not definite",
			gat(g("max-height:420px;grid-template-rows:repeat(auto-fill, 100px)", five...), 8),
			"0 307.08984375")
		check("and a definite min-height fixes it by growing to reach it, not fitting under it",
			gat(g("min-height:250px;grid-template-rows:repeat(auto-fill, 100px)", four...), 6),
			"0 382.08984375")
		check("and the areas size the explicit grid",
			gat(g(`grid-auto-columns:100px;grid-template-areas:'a b'`, p("grid-column:-2 / -1", "cd")), 0),
			gat(g(`grid-auto-columns:100px;grid-template-areas:'a b'`, p("grid-column:2", "cd")), 0))
		// AND A DEFINITE WIDTH DOES NOT HANG IT (D1053). The first text pass
		// lays out every box with children and a definite width before any
		// grid is placed, when an item's cells still hold `tg-line`'s raw
		// encodings: an area's packed names sum past 2^31, and `bl-grid`
		// pushed a row for each. The same `c` and `b` as above, row 2 across
		// both 100px columns centred (100px less half of `cd`) and row 1's
		// second column, below and beside a 60px first row -- and an
		// inline-grid by area, whose area is its only column.
		wareas := func(place string) string {
			return gat(g(`width:300px;grid-template-columns:100px 100px;grid-template-areas:'a b' 'c c'`,
				p("grid-area:1 / 1;line-height:60px", "ab"),
				p("justify-self:center;grid-area:"+place, "cd")), 2)
		}
		check("and a grid with a definite width places by area without hanging",
			wareas("c")+" / "+wareas("b")+" / "+
				gat(`<p>a <span style="display:inline-grid;width:100px;grid-template-areas:'h'"><span style="grid-area:h">cd</span></span></p>`, 2),
			"67.9921875 562.08984375 / 105.4921875 607.08984375 / 10.01953125 607.08984375")
	}
	// AND A LINK IS AN ANNOTATION (D956): `nome.link` has written the
	// dictionary since D759 and nothing found an `<a>`'s rectangles. One per
	// text box per line, so `<a>the <b>docs</b> here</a>` is three touching
	// ones; each starts at its first glyph and carries the resolved `href`;
	// the page names them in `/Annots`; and a `#name` link, which wants a
	// destination the file does not have yet, writes none.
	{
		pdf := string(dtDoc(`<p>see <a href="x/y">the <b>docs</b> here</a> and <a href="#top">top</a></p>`))
		annots := regexp.MustCompile(`/Subtype /Link /Rect \[([0-9.]+) [0-9.]+ ([0-9.]+) [0-9.]+\][^\n]*?/URI \(([^)]*)\)`).FindAllStringSubmatch(pdf, -1)
		got := fmt.Sprint(len(annots))
		if len(annots) == 3 {
			got = fmt.Sprintln(len(annots), annots[0][1], annots[0][2] == annots[1][1], annots[1][2] == annots[2][1], annots[0][3])
		}
		check("a link is an annotation per text box per line",
			got, "3 23.37890625 true true https://example.org/t/x/y\n")
		check("and its page names them in /Annots",
			fmt.Sprint(regexp.MustCompile(`/Annots \[[0-9]+ 0 R [0-9]+ 0 R [0-9]+ 0 R\]`).MatchString(pdf)), "true")
		// AND THE RECTANGLE IS WHERE THE TEXT IS: in a paragraph 40px in and a
		// line down, it starts at its first glyph and spans that glyph's
		// baseline -- and `/Annots` names the very objects that are the links.
		moved := string(dtDoc(`<p>x</p><div style="margin-left:40px"><p><a href="https://example.com/">go</a></p></div>`))
		mr := regexp.MustCompile(`([0-9]+) 0 obj\s*<</Type /Annot /Subtype /Link /Rect \[([0-9.]+) ([0-9.]+) [0-9.]+ ([0-9.]+)\]`).FindStringSubmatch(moved)
		gl := regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`).FindAllStringSubmatch(moved, -1)
		got = "no link"
		if mr != nil && len(gl) >= 2 {
			lo, _ := strconv.ParseFloat(mr[3], 64)
			hi, _ := strconv.ParseFloat(mr[4], 64)
			base, _ := strconv.ParseFloat(gl[1][2], 64)
			refs := regexp.MustCompile(`/Annots \[([0-9]+) 0 R\]`).FindStringSubmatch(moved)
			got = fmt.Sprintln(mr[2] == gl[1][1], lo < base && base < hi, refs != nil && refs[1] == mr[1])
		}
		check("and its rectangle is where its text is, named by its page",
			got, "true true true\n")
		// AND A `#name` LINK GOES TO A PLACE IN THE FILE (D957): an explicit
		// destination naming the PAGE OBJECT its target was placed on and the
		// target's top -- page two's object, 15pt below its top, under the
		// paragraph before it -- while a name nothing carries writes none.
		jump := string(renderText(`<html><head><style>` + fontCSS +
			`body{margin:0}p{font:16px A;line-height:20px;margin:0}</style></head><body>` +
			`<p><a href="#far">jump</a> <a href="#nobody">nowhere</a></p>` +
			`<p style="break-before:page">x</p><p id="far">target</p></body></html>`))
		dest := regexp.MustCompile(`/Dest \[([0-9]+) 0 R /XYZ null ([0-9.]+) null\]`).FindAllStringSubmatch(jump, -1)
		pagesObj := regexp.MustCompile(`([0-9]+) 0 obj\s*<</Type /Page `).FindAllStringSubmatch(jump, -1)
		got = fmt.Sprint(len(dest), " dests")
		if len(dest) == 1 && len(pagesObj) == 2 {
			got = fmt.Sprintln(strings.Count(jump, "/Subtype /Link"), dest[0][1] == pagesObj[1][1], dest[0][2])
		}
		check("a #name link goes to its target's page and top", got, "1 true 603.75\n")
		rootJump := string(renderText(`<html style="break-before:page"><head><style>` + fontCSS +
			`body,h1,p{margin:0}h1,p{font:16px A;line-height:20px}</style></head><body>` +
			`<h1 id="start">Start</h1><p><a href="#far">jump</a></p>` +
			`<p id="far" style="break-before:page">target</p></body></html>`))
		rootDests := regexp.MustCompile(`/Dest \[([0-9]+) 0 R /XYZ`).FindAllStringSubmatch(rootJump, -1)
		rootPages := regexp.MustCompile(`([0-9]+) 0 obj\s*<</Type /Page `).FindAllStringSubmatch(rootJump, -1)
		rootTargets := "missing"
		if len(rootDests) == 2 && len(rootPages) == 2 {
			rootTargets = fmt.Sprint(rootDests[0][1] == rootPages[1][1], " ", rootDests[1][1] == rootPages[0][1])
		}
		check("root break: link and bookmark use printed page objects", rootTargets, "true true")
		// AND TWO ELEMENTS WITH ONE `id` ARE THE FIRST'S (D1083): HTML's
		// indicated part is `the first element in tree order` with the id, so
		// the link lands on page two, not three, whichever way the hosts
		// index the ids.
		twice := string(renderText(`<html><head><style>` + fontCSS +
			`body{margin:0}p{font:16px A;line-height:20px;margin:0}</style></head><body>` +
			`<p><a href="#far">jump</a></p><p id="far" style="break-before:page">x</p>` +
			`<p id="far" style="break-before:page">y</p></body></html>`))
		dest2 := regexp.MustCompile(`/Dest \[([0-9]+) 0 R /XYZ`).FindAllStringSubmatch(twice, -1)
		pages2 := regexp.MustCompile(`([0-9]+) 0 obj\s*<</Type /Page `).FindAllStringSubmatch(twice, -1)
		got = fmt.Sprint(len(dest2), " dests ", len(pages2), " pages")
		if len(dest2) == 1 && len(pages2) == 3 {
			got = fmt.Sprint(dest2[0][1] == pages2[1][1])
		}
		check("an id two elements carry is the first's", got, "true")
		// AND IN A PAGE WITH MARGINS (D959) BOTH ARE MOVED WITH THE AREA: the
		// link starts 30px = 22.5pt in, and the target at the top of page
		// two's area is 300px - 20px = 280px = 210pt up.
		inBox := string(renderText(`<html><head><style>` + fontCSS +
			`@page{size:400px 300px;margin:20px 30px}` +
			`body{margin:0}p{font:16px A;line-height:20px;margin:0}</style></head><body>` +
			`<p><a href="#far">jump</a></p><p id="far" style="break-before:page">x</p></body></html>`))
		got = "no link"
		if r := regexp.MustCompile(`/Subtype /Link /Rect \[([0-9.]+) `).FindStringSubmatch(inBox); r != nil {
			got = r[1]
			if d := regexp.MustCompile(`/XYZ null ([0-9.]+) null`).FindStringSubmatch(inBox); d != nil {
				got += " " + d[1]
			}
		}
		check("and a page's margins move a link and its destination", got, "22.5 210")
		// AND HEADINGS ARE AN OUTLINE (D958): the UA sheet gives `h1`..`h6`
		// their own `bookmark-level`, and the file has an `/Outlines` the
		// catalog names, items nested by level, a closed item's negative
		// count hiding its child from the root's, a non-ASCII title as
		// UTF-16BE, and each item's destination on its own page.
		outl := string(renderText(`<html><head><style>` + fontCSS +
			`body{margin:0}h1,h2,h3,p{font:16px A;line-height:20px;margin:0}</style></head><body>` +
			`<h1>One</h1><h2>One a</h2><h2 style="bookmark-state:closed">One b</h2><h3>deep</h3>` +
			`<p style="break-before:page">x</p><h1>Twö</h1></body></html>`))
		item := func(title string) string {
			return regexp.MustCompile(`<</Title ` + regexp.QuoteMeta(title) + `[^\n]*`).FindString(outl)
		}
		root := regexp.MustCompile(`([0-9]+) 0 obj\s*<</Type /Outlines /First [0-9]+ 0 R /Last [0-9]+ 0 R /Count ([0-9]+)`).FindStringSubmatch(outl)
		pagesO := regexp.MustCompile(`([0-9]+) 0 obj\s*<</Type /Page `).FindAllStringSubmatch(outl, -1)
		got = "no outline"
		if root != nil && len(pagesO) == 2 {
			got = fmt.Sprintln(root[2],
				strings.Contains(outl, "/Outlines "+root[1]+" 0 R"),
				strings.Contains(item("(One)"), "/Count 2"),
				strings.Contains(item("(One b)"), "/Count -1"),
				strings.Contains(item("(deep)"), "/Parent"),
				strings.Contains(item("<FEFF0054007700F6>"), "/Dest ["+pagesO[1][1]+" 0 R"))
		}
		check("headings are an outline", got, "4 true true true true true\n")
		// AND `bookmark-label` IS THE TITLE (D965): a content list whose
		// strings are themselves and whose `content(text)` is the heading's
		// text with its white space collapsed; `content(before)`, which needs
		// generated content this does not reach, contributes nothing.
		label := func(v string) string {
			m := regexp.MustCompile(`<</Title \(([^)]*)\)`).FindStringSubmatch(string(dtDoc(
				`<h1 style="bookmark-label:` + v + `">  One   two </h1>`)))
			if m == nil {
				return "no title"
			}
			return m[1]
		}
		check("bookmark-label is the outline item's title",
			label(`'Part ' content(text)`)+" / "+label(`content()`)+" / "+label(`'Fixed'`)+" / "+
				label(`'a' content(before) 'b'`),
			"Part One two / One two / Fixed / ab")
		check("and a document with no heading has no outline",
			fmt.Sprint(strings.Contains(string(dtDoc(`<p>plain</p>`)), "/Outlines")), "false")
		// A LINK ACROSS TWO LINES IS TWO RECTANGLES, one a line.
		wrapped := string(dtDoc(`<p style="width:60px"><a href="https://example.com/">one two three</a></p>`))
		lows := map[string]bool{}
		for _, m := range regexp.MustCompile(`/Subtype /Link /Rect \[[0-9.]+ ([0-9.]+)`).FindAllStringSubmatch(wrapped, -1) {
			lows[m[1]] = true
		}
		check("and a link across lines is a rectangle a line",
			fmt.Sprintln(strings.Count(wrapped, "/Subtype /Link"), len(lows)), "3 3\n")
		// AND A DOCUMENT WITH NO LINK HAS NO `/Annots` AT ALL, the key being
		// optional -- asserted on a file that is otherwise whole.
		plain := string(dtDoc(`<p>no links</p>`))
		check("and a page with none has no /Annots",
			fmt.Sprint(strings.Contains(plain, "/Annots"), strings.HasPrefix(plain, "%PDF"), strings.Contains(plain, "%%EOF")),
			"false true true")
	}
	tall := `<p>ab<span style="font-size:32px;line-height:40px">cd</span></p><p>x</p>`
	flat := `<p>abcd</p><p>x</p>`
	check("a line holding a taller span is taller",
		fmt.Sprint(yAt(tall, true) < yAt(flat, true)), "true")
	check("and its baseline is lower",
		fmt.Sprint(yAt(tall, false) < yAt(flat, false)), "true")
	check("and the text after a larger span is pushed along",
		fmt.Sprint(lastX(`<p>ab<span style="font-size:32px">cd</span>ef</p>`) >
			lastX(`<p>ab<span>cd</span>ef</p>`)), "true")
	// AND `vertical-align` (D900), which no host read: every inline sat on its
	// line's baseline, so a `<sup>` was drawn level with the text beside it. Each
	// text box is drawn at its own baseline now, and a raised one makes room.
	sup := `<p>ab<span style="vertical-align:super;font-size:12px">cd</span></p>`
	sub := `<p>ab<span style="vertical-align:sub;font-size:12px">cd</span></p>`
	check("vertical-align: super draws a span above its line's baseline",
		fmt.Sprint(yAt(sup, true) > yAt(sup, false)), "true")
	check("and sub below it",
		fmt.Sprint(yAt(sub, true) < yAt(sub, false)), "true")
	// AND A `super` INSIDE A `super` IS RAISED TWICE (D935): every inline box
	// hung from the strut, so the inner one was raised once, level with the
	// outer. It hangs from its parent inline box now -- even one with no text
	// of its own, which comes onto the line with it.
	tmYs := func(body string) []float64 {
		var ys []float64
		// EACH RUN ONCE: a run's `Tm` can appear twice in a row, so equal
		// neighbours are one baseline.
		for _, m := range regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1) {
			v, _ := strconv.ParseFloat(string(m[1]), 64)
			if len(ys) == 0 || ys[len(ys)-1] != v {
				ys = append(ys, v)
			}
		}
		return ys
	}
	nest := tmYs(`<p>ab<span style="vertical-align:super">cd<span style="vertical-align:super">ef</span></span></p>`)
	check("a super inside a super is raised above it",
		fmt.Sprint(len(nest) == 3 && nest[2] > nest[1] && nest[1] > nest[0]), "true")
	bare := tmYs(`<p>ab<span style="vertical-align:super"><span style="vertical-align:super">ef</span></span></p>`)
	once := tmYs(`<p>ab<span style="vertical-align:super">ef</span></p>`)
	check("and an outer span with no text still raises what it holds",
		fmt.Sprint(len(bare) == 2 && len(once) == 2 && bare[1]-bare[0] > once[1]-once[0]), "true")
	// AND BY THE FONT'S OWN `OS/2` OFFSETS (D934), where it has them: a 12px
	// superscript is raised `ySuperscriptYOffset` at 12px and a subscript
	// lowered `ySubscriptYOffset`, in points 9 over the em square.
	{
		up := float64(metrics.UnitsPerEm(realFont))
		raise := yAt(sup, true) - yAt(sup, false)
		lower := yAt(sub, false) - yAt(sub, true)
		check("and by the font's own superscript and subscript offsets",
			fmt.Sprint(math.Abs(raise-float64(metrics.SuperscriptYOffset(realFont))*9/up) < 0.05,
				math.Abs(lower-float64(metrics.SubscriptYOffset(realFont))*9/up) < 0.05),
			"true true")
	}
	// AND A COMPUTED `font-size` PER ELEMENT (D901): every host resolved a
	// font size against the ROOT's, so `smaller` was nought and `2em` twice the
	// root's. A `<sup>` -- the user agent's `smaller` and `super` -- is raised
	// and drawn at five-sixths of its paragraph's size now.
	tf := func(body, size string) bool {
		return bytes.Contains(dtDoc(body), []byte(" "+size+" Tf"))
	}
	realSup := `<p>ab<sup>cd</sup></p>`
	// FIVE-SIXTHS OF 16px IS 853 LayoutUnits, which prints a hair under 10pt.
	near10 := false
	for _, m := range regexp.MustCompile(` ([0-9.]+) Tf`).FindAllSubmatch(dtDoc(realSup), -1) {
		if v, _ := strconv.ParseFloat(string(m[1]), 64); v > 9.9 && v < 10.1 {
			near10 = true
		}
	}
	check("a sup is drawn smaller and above its line's baseline",
		fmt.Sprint(near10, yAt(realSup, true) > yAt(realSup, false)), "true true")
	check("and 2em and 150% are of the parent's size",
		fmt.Sprint(tf(`<p style="font-size:10px">a<span style="font-size:2em">b</span></p>`, "15"),
			tf(`<p style="font-size:10px">a<span style="font-size:150%">b</span></p>`, "11.25")),
		"true true")
	check("and an inherited 2em is its writer's and not doubled again",
		fmt.Sprint(tf(`<p>a<span style="font-size:2em"><span>b</span></span></p>`, "24"),
			tf(`<p>a<span style="font-size:2em"><span>b</span></span></p>`, "48")), "true false")
	// AND `em` IN EVERY OTHER LENGTH (D902): `lengthLu` filled `em` from the
	// root, so a span's `letter-spacing: 1em` was sixteen pixels in any font, a
	// unitless `line-height` was nought, and an `em` margin the root's.
	// AND NO LETTER SPACING AT A LINE'S END (D909), css-text-3 §9.2: a
	// right-aligned line stopped one spacing short of the edge. Its last glyph
	// ends at the edge whatever the spacing now.
	check("a right-aligned line ends at the edge with letter-spacing",
		fmt.Sprint(lastX(`<p style="text-align:right;letter-spacing:10px">ab</p>`) ==
			lastX(`<p style="text-align:right">ab</p>`)), "true")
	check("a span's 1em letter-spacing is its own em",
		fmt.Sprint(lastX(`<p>ab<span style="font-size:32px;letter-spacing:1em">cd</span>ef</p>`) ==
			lastX(`<p>ab<span style="font-size:32px;letter-spacing:32px">cd</span>ef</p>`)), "true")
	check("and an inherited 1em is its writer's and not the child's",
		fmt.Sprint(lastX(`<p style="font-size:10px;letter-spacing:1em">ab<span style="font-size:40px">cd</span>ef</p>`) ==
			lastX(`<p style="font-size:10px;letter-spacing:10px">ab<span style="font-size:40px">cd</span>ef</p>`)), "true")
	check("and a unitless line-height multiplies the font size",
		fmt.Sprint(yAt(`<p style="line-height:2">ab</p><p>x</p>`, true) ==
			yAt(`<p style="line-height:32px">ab</p><p>x</p>`, true)), "true")
	check("and an em margin is the element's own em",
		fmt.Sprint(firstX(`<p style="font-size:20px;margin-left:1em">x</p>`) ==
			firstX(`<p style="font-size:20px;margin-left:20px">x</p>`)), "true")
	// AND `text-decoration` (D904), which no host read: a `<u>` drew no line.
	// Each decorated text box's lines are filled strokes now, under the glyphs
	// for an underline or overline and over them for a line-through, from the
	// font's own `post` position and thickness.
	fills := func(pdf []byte) int { return bytes.Count(pdf, []byte("\nh\nf\n")) }
	under := dtDoc(`<p>ab <u>cd</u></p>`)
	check("a u draws one underline and plain text none",
		fmt.Sprint(fills(under), fills(dtDoc(`<p>ab cd</p>`))), "1 0")
	struck := string(dtDoc(`<p>ab <s>cd</s></p>`))
	check("and an s strikes its text through after drawing it",
		fmt.Sprint(strings.LastIndex(struck, "\nh\nf\n") > strings.LastIndex(struck, " Tj\n")), "true")
	check("and a paragraph's underline reaches a span inside it",
		fmt.Sprint(fills(dtDoc(`<p style="text-decoration:underline">ab <span>cd</span></p>`))), "2")
	// AND EACH DECORATING BOX'S LINES IN ITS OWN COLOUR, THICKNESS AND STYLE
	// (D917): a red paragraph's underline around a blue span's line-through was
	// drawn blue twice, the innermost colour; `double` drew one line, and
	// `text-decoration-thickness` was not read.
	check("a decorating box's line is in its own colour",
		fmt.Sprint(bytes.Contains(dtDoc(`<p style="color:#ff0000;text-decoration:underline"><span style="color:#0000ff;text-decoration:line-through">ab</span></p>`),
			[]byte("0.99609375 0 0 rg"))), "true")
	check("and a double underline is two strokes",
		fmt.Sprint(fills(dtDoc(`<p>ab <u style="text-decoration-style:double">cd</u></p>`))), "2")
	strokeH := func(pdf []byte) string {
		m := regexp.MustCompile(`[0-9.]+ ([0-9.]+) m\n[0-9.]+ [0-9.]+ l\n[0-9.]+ ([0-9.]+) l\n`).FindSubmatch(pdf)
		if m == nil {
			return "none"
		}
		a, _ := strconv.ParseFloat(string(m[1]), 64)
		b, _ := strconv.ParseFloat(string(m[2]), 64)
		return fmt.Sprintf("%.2f", math.Abs(a-b))
	}
	check("and text-decoration-thickness sets a stroke's height",
		strokeH(dtDoc(`<p>ab <u style="text-decoration-thickness:4px">cd</u></p>`)), "3.00")
	strokeY := func(pdf []byte) float64 {
		m := regexp.MustCompile(`[0-9.]+ ([0-9.]+) m\n`).FindSubmatch(pdf)
		if m == nil {
			return -1
		}
		v, _ := strconv.ParseFloat(string(m[1]), 64)
		return v
	}
	over := dtDoc(`<p><span style="text-decoration-line:overline">ab</span></p>`)
	check("and an overline sits above the baseline and an underline below it",
		fmt.Sprint(strokeY(over) > yAt(`<p>ab</p>`, false), strokeY(under) < yAt(`<p>ab</p>`, false)),
		"true true")
	// AND `dotted`, `dashed` AND `wavy` ARE DRAWN AS THEY SAY (D933), where all
	// three drew solid: a dotted line is round dots, a dashed one dashes -- the
	// runs a border side is -- and a wavy one one band of many points. And a
	// line-through sits where the font's `OS/2` puts it.
	pts := func(pdf []byte) int { return bytes.Count(pdf, []byte(" l\n")) }
	dotted := dtDoc(`<p>abcdefgh <u style="text-decoration-style:dotted">cdefghijkl</u></p>`)
	dashed := dtDoc(`<p>abcdefgh <u style="text-decoration-style:dashed">cdefghijkl</u></p>`)
	wavy := dtDoc(`<p>abcdefgh <u style="text-decoration-style:wavy">cdefghijkl</u></p>`)
	solidU := dtDoc(`<p>abcdefgh <u>cdefghijkl</u></p>`)
	check("a dotted underline is many round dots and a dashed one fewer dashes",
		fmt.Sprint(fills(dotted) > fills(dashed), fills(dashed) > 1,
			pts(dotted) > 20*fills(dotted)), "true true true")
	check("and a wavy one is one band of many points",
		fmt.Sprint(fills(wavy), pts(wavy) > pts(solidU)+20), "1 true")
	{
		up := float64(metrics.UnitsPerEm(realFont))
		want := yAt(`<p>ab</p>`, false) + float64(metrics.StrikeoutPosition(realFont))*12/up
		got := strokeY(dtDoc(`<p><s>ab</s></p>`))
		check("and a line-through's top is the font's own strikeout position",
			fmt.Sprint(math.Abs(got-want) < 0.05), "true")
	}
	// AND `tab-size` (D905), which no host read: a preserved tab went only as
	// far as the font's glyph for it. It reaches the next stop now -- eight
	// spaces by default, or what `tab-size` says -- and draws nothing.
	tabDoc := func(style, text string) string {
		return "<p style=\"white-space:pre;" + style + "\">" + text + "</p>"
	}
	check("a tab reaches the stop eight spaces along",
		fmt.Sprint(lastX(tabDoc("", "\tb")) == lastX(tabDoc("", "        b"))), "true")
	check("and tab-size 4 the one four along",
		fmt.Sprint(lastX(tabDoc("tab-size:4", "\tb")) == lastX(tabDoc("", "    b"))), "true")
	check("and a length tab-size is itself",
		fmt.Sprint(lastX(tabDoc("tab-size:40px", "\tb"))), "30")
	check("and the tab draws nothing",
		fmt.Sprint(tjs(dtDoc(tabDoc("", "\tb")))), "1")
	// AND A TAB ON A WRAPPED LINE IS MEASURED FROM THAT LINE'S START (D936):
	// its stop was measured from where the line would have started had only
	// newlines ended lines, so a tab wrapping moved reached the wrong stop. The
	// `c` after `bb` and a tab lands where it does on a line of its own.
	wrapped := lastX(`<p style="white-space:pre-wrap;width:80px">aaaaaaaa bb` + "\t" + `c</p>`)
	alone := lastX(`<p style="white-space:pre">bb` + "\t" + `c</p>`)
	check("and a tab on a wrapped line reaches its stop from that line's start",
		fmt.Sprint(math.Abs(wrapped-alone) < 0.01), "true")
	raised := `<p>ab<span style="vertical-align:4px">cd</span></p>`
	check("and a length raises a box by itself",
		fmt.Sprintf("%.2f", yAt(raised, true)-yAt(raised, false)), "3.00")
	check("and a box raised far enough makes its line taller",
		fmt.Sprint(yAt(`<p>ab<span style="vertical-align:20px">cd</span></p><p>x</p>`, true) <
			yAt(flat, true)), "true")
	// AND `visibility: hidden` PAINTS NOTHING AND KEEPS ITS SPACE (D889):
	// no host read it, so a hidden element drew like any other.
	check("a hidden paragraph draws no glyphs",
		fmt.Sprint(tjs(dtDoc(`<p style="visibility:hidden">ab</p>`))), "0")
	lastY := func(body string) string {
		m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1)
		if len(m) == 0 {
			return "none"
		}
		return string(m[len(m)-1][1])
	}
	check("and the paragraph after it lands where it would",
		fmt.Sprint(lastY(`<p style="visibility:hidden">ab</p><p>c</p>`) ==
			lastY(`<p>ab</p><p>c</p>`)), "true")
	check("and a hidden box paints no background",
		fmt.Sprint(bytes.Contains(dtDoc(`<div style="visibility:hidden;background-color:#ff0000;height:10px"></div>`),
			[]byte("0.99609375 0 0 rg")), bytes.Contains(dtDoc(`<div style="background-color:#ff0000;height:10px"></div>`),
			[]byte("0.99609375 0 0 rg"))), "false true")
	// AND `<br>` IS A FORCED BREAK AND `<wbr>` AN OPPORTUNITY (D863), which
	// HTML's sheet says with values nome does not have: `<br>` breaks the
	// line, and `<wbr>` lets a word too wide for its line break there.
	// AND `hyphens: auto` HYPHENATES A KNOWN LANGUAGE (D894): the patterns and
	// the fit had been gated since P3.12 and no host asked for them. A word too
	// wide for its column breaks at a pattern point, each broken line draws a
	// hyphen, and a document with no `lang` is not hyphenated at all.
	hy := func(lang, hyphens string) (int, int) {
		body := `<p ` + lang + ` style="width:40px;hyphens:` + hyphens + `">hyphenation</p>`
		return linesOf(body), tjs(dtDoc(body))
	}
	l0, g0 := hy(`lang="en"`, "manual")
	l1, g1 := hy(`lang="en"`, "auto")
	l2, _ := hy("", "auto")
	check("hyphens: auto breaks a word too wide for its column",
		fmt.Sprint(l0, l1 > 1), "1 true")
	check("and each broken line draws a hyphen",
		fmt.Sprint(g1-g0 == l1-1), "true")
	check("and a document of no known language is not hyphenated",
		fmt.Sprint(l2), "1")
	// AND A HYPHENATED PARAGRAPH KEEPS ITS INDENT (D899): `ln-fit-hyphens` had
	// no first-line indent, so the first line was fitted to the whole column
	// and then drawn `text-indent` further in -- past the column's end.
	hyIndent := func(indent string) int {
		return linesOf(`<p lang="en" style="width:120px;hyphens:auto;text-indent:` +
			indent + `">hyphenation hyphenation hyphenation</p>`)
	}
	check("a hyphenated paragraph's first line is shortened by its indent",
		fmt.Sprint(hyIndent("90px") > hyIndent("0")), "true")
	check("a br breaks the line",
		fmt.Sprint(linesOf("<p>ab<br>cd</p>")), "2")
	check("and a wbr is where a word too wide for its line may break",
		fmt.Sprint(linesOf(`<p style="width:40px">abcdef<wbr>ghijkl</p>`),
			linesOf(`<p style="width:40px">abcdefghijkl</p>`)), "2 1")
	check("a closed details draws its summary and not what it holds",
		fmt.Sprint(tjs(dtDoc(`<details open><summary>Hi</summary><p>hello</p></details>`))-
			closedHi, closedHi == tjs(dtDoc(`<details><summary>Hi</summary></details>`))),
		"5 true")
	// THE DEFAULT SUMMARY IS `Details`, and the author's summary REPLACES it
	// rather than joining it -- the first slot takes the author's.
	check("and one with no summary shows the default, Details",
		fmt.Sprint(tjs(dtDoc(`<details open><p>hello</p></details>`))-
			tjs(dtDoc(`<details><p>hello</p></details>`)),
			bytes.Contains(dtDoc(`<details><p>hello</p></details>`), []byte("<0044>"))),
		"5 true")
	// AND ONLY THE FIRST `summary` IS THE SUMMARY: a second one is content, and
	// hidden with the rest while the element is closed.
	check("and a second summary is content",
		fmt.Sprint(tjs(dtDoc(`<details><summary>Hi</summary><summary>hello</summary></details>`)) ==
			closedHi-0), "true")
	// AND A LIST ITEM'S MARKER IS ITS `list-style-type` (D862), css-lists-3 §3.2's
	// third condition: `disc` is `•`, and `decimal` numbers the items from the
	// `list-item` counter -- so the copied text holds a `2` and a `.` that no
	// list item wrote.
	olDoc := dtDoc(`<ol style="font:16px A;line-height:20px;list-style:decimal inside;` +
		`margin:0;padding:0"><li>b</li><li>c</li></ol>`)
	check("a decimal list's markers are its numbers",
		fmt.Sprint(bytes.Contains(olDoc, []byte("<0031>")),
			bytes.Contains(olDoc, []byte("<0032>")), bytes.Contains(olDoc, []byte("<002E>"))),
		"true true true")
	// AND THE COUNTER PROPERTIES ARE READ: `counter-increment: list-item 2`
	// numbers the items 2 and 4 -- the explicit amount replaces the implicit
	// one, css-lists-3 §4.6 -- so a `4` is copied and a `1` is not.
	byTwo := dtDoc(`<style>li{counter-increment:list-item 2}</style>` +
		`<ol style="font:16px A;line-height:20px;list-style:decimal inside;` +
		`margin:0;padding:0"><li>b</li><li>c</li></ol>`)
	check("and counter-increment on a list item is its step",
		fmt.Sprint(bytes.Contains(byTwo, []byte("<0034>")),
			bytes.Contains(byTwo, []byte("<0031>"))), "true false")
	// AND `<ol start>` AND `<li value>` ARE HINTS (D870), HTML §15.3.8:
	// `counter-reset: list-item start-1` and `counter-set: list-item value`,
	// each parsed with HTML's rules for parsing integers and written as a
	// per-document sheet of zero-specificity rules.
	numbers := func(pre, ol, items string) string {
		pdf := dtDoc(pre + `<ol ` + ol + ` style="font:16px A;line-height:20px;` +
			`list-style:decimal inside;margin:0;padding:0">` + items + `</ol>`)
		out := ""
		for _, d := range "0123456789" {
			if bytes.Contains(pdf, []byte(fmt.Sprintf("<%04X>", d))) {
				out += string(d)
			}
		}
		return out
	}
	check("an ol's start is its first number",
		numbers("", "start=5", "<li>b</li><li>c</li>"), "56")
	check("and an li's value is its own, and the next one follows it",
		numbers("", "", "<li>b</li><li value=7>c</li><li>d</li>"), "178")
	check("and start is parsed as HTML parses an integer",
		numbers("", `start=" +3abc"`, "<li>b</li>"), "3")
	check("and a quote in it does not break the hint",
		numbers("", `start='4"'`, "<li>b</li>"), "4")
	check("and a start that is not an integer is no hint",
		numbers("", "start=x", "<li>b</li><li>c</li>"), "12")
	check("and nor is a sign with no digit after it",
		numbers("", `start="-."`, "<li>b</li><li>c</li>"), "12")
	check("and start=0 numbers from nought",
		numbers("", "start=0", "<li>b</li>"), "0")
	// AND AN ELEMENT THAT GENERATES NO BOX COUNTS NOTHING (HK.5), css-lists-3
	// 4.5: its counter properties `must have no effect` -- so a hidden item's
	// `counter-increment: list-item 5` leaves the third item at 2, not 7.
	check("and a display:none element's counter-increment does nothing",
		numbers("<style>.h{display:none;counter-increment:list-item 5}</style>", "",
			`<li>b</li><li class="h">c</li><li>d</li>`), "12")
	// AND A REVERSED LIST COUNTS DOWN (D871): `reversed(list-item)`, whose
	// start with no `start` attribute is the number of items, and whose
	// implicit increment is -1. The digit set loses the ORDER, so each row
	// names digits only the right answer has.
	// A LAST ITEM OF 9 MAKES THE START 11 -- §4.4.2 counts the items before
	// the set, adds the set, and adds one more step -- so the list is 11,
	// 10, 9 where a forward one would be 1, 2, 9.
	check("a reversed list counts down to its last item",
		numbers("", "reversed", "<li>b</li><li>c</li><li value=9>d</li>"), "019")
	check("and a reversed list with a start counts down from it",
		numbers("", "reversed start=5", "<li>b</li><li>c</li>"), "45")
	check("and a value inside one resets it, and the count goes on down",
		numbers("", "reversed", "<li>b</li><li value=7>c</li><li>d</li>"), "678")
	// AND A REVERSED LIST'S START COUNTS ONLY ITS OWN ITEMS: a nested
	// forward list is another scope, so the outer 2, 1 does not become 5, 4.
	check("and a nested list's items are not the reversed list's",
		numbers("", "reversed", "<li>b<ol><li>x</li><li>y</li><li>z</li></ol></li><li>c</li>"),
		"123")
	check("and an author's counter-reset beats the hint",
		numbers("<style>ol{counter-reset:list-item}</style>", "start=5",
			"<li>b</li><li>c</li>"), "12")
	// AND A STYLE'S RANGE, ITS DEFAULT SIGN AND ITS PAD (D872): `cs-represent`
	// called `cs-format` bare, so `decimal-leading-zero` never padded, a
	// negative item lost its minus, and `lower-roman` wrote 4000 as MMMM
	// where its `range: 1 3999` sends it to `decimal`.
	styled := func(style, ol, items string) string {
		pdf := dtDoc(`<style>ol{list-style-type:` + style + ` !important}</style>` +
			`<ol ` + ol + ` style="font:16px A;line-height:20px;` +
			`list-style:decimal inside;margin:0;padding:0">` + items + `</ol>`)
		out := ""
		for _, d := range "-0123456789" {
			if bytes.Contains(pdf, []byte(fmt.Sprintf("<%04X>", d))) {
				out += string(d)
			}
		}
		return out
	}
	check("decimal-leading-zero pads an item to two digits",
		styled("decimal-leading-zero", "start=5", "<li>b</li>"), "05")
	check("and a negative item keeps its minus, the sign counted in the width",
		styled("decimal-leading-zero", "start=-4", "<li>b</li>"), "-4")
	check("and a decimal negative has its minus",
		styled("decimal", "start=-2", "<li>b</li>"), "-2")
	check("and a value outside a style's range falls back to decimal",
		styled("lower-roman", "start=4000", "<li>b</li>"), "04")
	// AND A DISCLOSURE TRIANGLE POINTS BY THE WRITING MODE (D873), §6.3's
	// `must respond to the writing mode of the element`: closed points to the
	// inline end, open to the block end.
	tri := func(style, css string) string {
		pdf := dtDoc(`<ul style="font:16px A;line-height:20px;list-style:` + style +
			` inside;margin:0;padding:0;` + css + `"><li>b</li></ul>`)
		out := ""
		for _, c := range []rune{0x25B8, 0x25C2, 0x25BE, 0x25B4} {
			if bytes.Contains(pdf, []byte(fmt.Sprintf("<%04X>", c))) {
				out += string(c)
			}
		}
		return out
	}
	for _, c := range [][3]string{
		{"disclosure-closed", "", "▸"},
		{"disclosure-closed", "direction:rtl", "◂"},
		{"disclosure-open", "", "▾"},
		{"disclosure-closed", "writing-mode:vertical-rl", "▾"},
		{"disclosure-closed", "writing-mode:vertical-rl;direction:rtl", "▴"},
		{"disclosure-open", "writing-mode:vertical-rl", "◂"},
		{"disclosure-open", "writing-mode:vertical-lr", "▸"},
	} {
		check("a "+c[0]+" marker in "+c[1]+" points its way", tri(c[0], c[1]), c[2])
	}
	// AND `caption-side` PUTS A CAPTION AT ITS END OF THE TABLE (D875), CSS 2.2
	// §17.4.1: `top` above and `bottom` below, whatever the document order --
	// the box tree kept document order either side of the grid. The caption
	// is the line with two glyphs and the cell the line with one; PDF's y
	// grows UP the page.
	capAbove := func(table string) string {
		m := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(
			`<table style="font:16px A;line-height:20px;border-spacing:0">`+table+
				`</table>`), -1)
		count := map[string]int{}
		for _, x := range m {
			count[string(x[1])]++
		}
		capY, cellY := -1.0, -1.0
		for y, n := range count {
			v, _ := strconv.ParseFloat(y, 64)
			if n == 2 {
				capY = v
			}
			if n == 1 {
				cellY = v
			}
		}
		if capY < 0 || cellY < 0 {
			return "missing"
		}
		return fmt.Sprint(capY > cellY)
	}
	check("a caption written after the rows is still drawn above them",
		capAbove(`<tr><td>x</td></tr><caption>yy</caption>`), "true")
	check("and caption-side: bottom draws one written before them below",
		capAbove(`<caption style="caption-side:bottom">yy</caption><tr><td>x</td></tr>`),
		"false")
	check("and a disc list's marker is a bullet",
		fmt.Sprint(bytes.Contains(dtDoc(`<ul style="font:16px A;line-height:20px;`+
			`list-style:disc inside;margin:0;padding:0"><li>b</li></ul>`), []byte("<2022>"))),
		"true")

	// AND A LIGATURE COPIES AS EVERY CHARACTER IT DREW, which until D854 it
	// did not: `fi` in LookupsLatin is ONE glyph, 57, and its entry named the
	// `f` alone, so a reader copying `fix` got `fx`. §9.10.3 allows a string.
	ligFace, lErr := os.ReadFile(filepath.Join(os.Args[1], "..", "fonts",
		"LookupsLatin.ttf"))
	if lErr != nil {
		check("the ligature face is readable", lErr.Error(), "nil")
	}
	ligCfg := nomeapi.NewConfig()
	ligCfg.BaseURL = "https://example.org/l/"
	ligCfg.Resolver("https", func(u string) resources.Outcome {
		return resources.Outcome{Kind: resources.Found, Bytes: ligFace}
	})
	ligPDF := readable(nomeapi.New(ligCfg).Render(`<html><head><style>`+
		fontCSS+`body{margin:0;display:contents}`+
		`p{font:16px A;line-height:20px;width:400px;margin:0}`+
		`</style></head><body><p>fix</p></body></html>`, nomeapi.Medium{
		Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
		Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
	}))
	check("a ligature is one glyph drawn",
		fmt.Sprint(bytes.Count(ligPDF, []byte(" Tj\n"))), "2")
	check("and copies as both of its characters",
		fmt.Sprint(bytes.Contains(ligPDF, []byte("<0039> <00660069>\n"))),
		"true")
	check("in a map of two entries, not three",
		fmt.Sprint(bytes.Contains(ligPDF, []byte("\n2 beginbfchar\n"))), "true")

	// AND A PICTURE REACHES THE PAGE, which needs an image XObject: Table 89's
	// dictionary with the JPEG's own bytes as its stream (SPEC 2.3: `JPEG ...
	// pass through as DCTDecode without re-encoding`). `pi-jpeg` has written that
	// since P5.6 and nothing called it.
	renderImg := func(html string, pic []byte) []byte {
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/p/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			return resources.Outcome{Kind: resources.Found, Bytes: pic}
		})
		g := nomeapi.New(cfg)
		return readable(g.Render(html, nomeapi.Medium{
			Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
			Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
		}))
	}
	imgHTML := `<html><head><style>body{margin:0;display:contents}` +
		`img{display:block;margin:0;width:80px;height:40px}` +
		`</style></head><body><img src=p.jpg></body></html>`
	jpgPDF := renderImg(imgHTML, oneJPEG(40, 20))
	check("a document with a JPEG renders to a PDF",
		fmt.Sprint(bytes.HasPrefix(jpgPDF, []byte("%PDF-1.7\n%"))), "true")
	for _, want := range []string{"/Subtype /Image", "/Filter /DCTDecode",
		"/Width 40", "/Height 20", "/XObject << /Im0 "} {
		check("and it carries "+want,
			fmt.Sprint(bytes.Contains(jpgPDF, []byte(want))), "true")
	}
	// AND THE CONTENT STREAM PAINTS IT: `q w 0 0 h x y cm /Im0 Do Q`, the picture
	// scaled to its box -- 80 by 40 CSS pixels is 60 by 30 PDF units -- and moved
	// to the flip of its BOTTOM edge.
	check("and the content stream paints it into its box",
		fmt.Sprint(bytes.Contains(jpgPDF, []byte("60 0 0 30 0 "))), "true")
	check("with a Do",
		fmt.Sprint(bytes.Contains(jpgPDF, []byte("/Im0 Do\n"))), "true")
	// AND THE JPEG'S BYTES ARE IN THE FILE WHOLE, which is what `pass through`
	// means: the reader does the decoding it was going to do anyway.
	check("and the JPEG's own bytes are the stream",
		fmt.Sprint(bytes.Contains(jpgPDF, oneJPEG(40, 20))), "true")
	// AND A PNG IS NOT DRAWN YET, and neither is it NAMED -- which is the half
	// that keeps the file valid: a `Do` for an XObject that was never written is
	// a page a reader refuses.
	// AND A PNG PASSES THROUGH TOO, when PDF can reproduce it exactly (D849): its
	// IDAT is a zlib stream whose rows carry PNG's own filter bytes, and
	// `/Predictor 15` undoes them -- so the file's bytes are the stream. THE
	// HARNESS BUILDS A REAL PNG for this, because `onePNG` is a header with no
	// IDAT: a picture with no samples is undrawable, and a row that relied on it
	// said `a PNG writes nothing yet` for a reason that was no longer true.
	greyPNG := tinyPNG(4, 2, 0)
	pngPDF := renderImg(imgHTML, greyPNG)
	check("a document with a greyscale PNG is a PDF",
		fmt.Sprint(bytes.HasPrefix(pngPDF, []byte("%PDF-1.7\n%")) &&
			bytes.HasSuffix(pngPDF, []byte("%%EOF\n"))), "true")
	for _, want := range []string{"/Subtype /Image", "/Filter /FlateDecode",
		"/Predictor 15", "/ColorSpace /DeviceGray", "/Width 4", "/Height 2",
		"/Im0 Do\n"} {
		check("and it carries "+want,
			fmt.Sprint(bytes.Contains(pngPDF, []byte(want))), "true")
	}
	// AND THE STREAM IS THE PNG'S OWN IDAT, which is what `undecoded` means.
	check("and the stream is the PNG's own compressed rows",
		fmt.Sprint(bytes.Contains(pngPDF, pngIDAT(greyPNG))), "true")
	// AND A PNG WITH ALPHA IS DRAWN, which until D855 it was not: PDF carries
	// alpha in a separate `/SMask` image, so the samples are DECODED -- colour
	// and alpha split into two planes, each deflated -- and the colour image
	// names the mask. The planes are compared with what Go computes from the
	// same pixels, so a mask that was the wrong channel or a row out of place
	// fails here.
	pix := func(x, y, c int) byte { return byte((x*37 + y*11 + c*53) & 0xFF) }
	rgba := buildPNG(4, 2, 6, false, nil, nil, pix)
	rgbaPDF := renderImg(imgHTML, rgba)
	rgbaImgs := imagesOf(rgbaPDF)
	var wantRGB, wantA []byte
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			wantRGB = append(wantRGB, pix(x, y, 0), pix(x, y, 1), pix(x, y, 2))
			wantA = append(wantA, pix(x, y, 3))
		}
	}
	colourOf, maskOf := splitImages(rgbaImgs)
	check("an RGBA PNG is two images, a colour and its mask",
		fmt.Sprint(len(rgbaImgs), colourOf != nil, maskOf != nil), "2 true true")
	if colourOf != nil && maskOf != nil {
		check("and the colour is the RGB of every pixel",
			fmt.Sprint(bytes.Equal(colourOf.plain, wantRGB)), "true")
		check("and the mask is the alpha of every pixel",
			fmt.Sprint(bytes.Equal(maskOf.plain, wantA)), "true")
		check("and the colour is RGB with no predictor, naming the mask",
			fmt.Sprint(strings.Contains(colourOf.dict, "/ColorSpace /DeviceRGB"),
				strings.Contains(colourOf.dict, "/DecodeParms")), "true false")
		check("and the mask is grey, eight bits, with no predictor",
			fmt.Sprint(strings.Contains(maskOf.dict, "/ColorSpace /DeviceGray"),
				strings.Contains(maskOf.dict, "/BitsPerComponent 8"),
				strings.Contains(maskOf.dict, "/DecodeParms")), "true true false")
	}
	check("and the page draws it once",
		fmt.Sprint(bytes.Count(rgbaPDF, []byte(" Do\n"))), "1")
	// AND A 16-BIT ALPHA IS A 16-BIT MASK, which no 8-bit fixture can tell from
	// the colour's depth: `pr-alpha-depth` keeps the channel's own sixteen bits
	// rather than throw half away. Grey-and-alpha, so the colour is one channel.
	ga16 := buildPNGDepth(2, 2, 4, 16, false, nil, nil, pix)
	gc, gm := splitImages(imagesOf(renderImg(imgHTML, ga16)))
	var wantG16, wantA16 []byte
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			wantG16 = append(wantG16, pix(x, y, 0), ^pix(x, y, 0))
			wantA16 = append(wantA16, pix(x, y, 1), ^pix(x, y, 1))
		}
	}
	check("a 16-bit grey-and-alpha PNG is a 16-bit grey and a 16-bit mask",
		fmt.Sprint(gc != nil && gm != nil && bytes.Equal(gc.plain, wantG16) &&
			bytes.Equal(gm.plain, wantA16) &&
			strings.Contains(gc.dict, "/ColorSpace /DeviceGray") &&
			strings.Contains(gm.dict, "/BitsPerComponent 16")), "true")
	// AND `tRNS` ON A PALETTE IS A MASK TOO: its table gives the first entries an
	// alpha, and every index past the table is opaque. AND THE COLOUR STILL
	// PASSES THROUGH -- SPEC §2.3's `still passes through, with the mask written
	// beside it` -- so its stream is the file's IDAT, under PNG's predictor.
	idx := func(x, y, c int) byte { return byte((x + 2*y) % 3) }
	palPNG := buildPNG(3, 3, 3, false, []byte{255, 0, 0, 0, 255, 0, 0, 0, 255},
		[]byte{0, 128}, idx)
	palImgs := imagesOf(renderImg(imgHTML, palPNG))
	var wantPalA []byte
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			i := idx(x, y, 0)
			wantPalA = append(wantPalA, map[byte]byte{0: 0, 1: 128, 2: 255}[i])
		}
	}
	pc, pm := splitImages(palImgs)
	check("a palette PNG with tRNS is its own IDAT and a mask",
		fmt.Sprint(pc != nil && pm != nil && bytes.Equal(pc.raw, pngIDAT(palPNG)) &&
			strings.Contains(pc.dict, "/Predictor 15") &&
			bytes.Equal(pm.plain, wantPalA) &&
			strings.Contains(pc.dict, "/Indexed")), "true")
	// AND `tRNS` ON RGB IS A COLOUR KEY: the one pixel whose colour is the key is
	// see-through and every other is opaque.
	key := []byte{0, pix(1, 0, 0), 0, pix(1, 0, 1), 0, pix(1, 0, 2)}
	keyPNG := buildPNG(3, 2, 2, false, nil, key, pix)
	kc, km := splitImages(imagesOf(renderImg(imgHTML, keyPNG)))
	check("an RGB PNG with a colour key masks that one pixel",
		fmt.Sprint(km != nil && bytes.Equal(km.plain,
			[]byte{255, 0, 255, 255, 255, 255})), "true")
	check("and its colour passes through",
		fmt.Sprint(kc != nil && bytes.Equal(kc.raw, pngIDAT(keyPNG))), "true")
	// AND AN INTERLACED PNG IS REASSEMBLED: Adam7's seven passes put back where
	// they came from, into one picture with no mask. 5 by 5 reaches six passes.
	lace := func(x, y, c int) byte { return byte(x*50 + y*7) }
	laceImgs := imagesOf(renderImg(imgHTML, buildPNG(5, 5, 0, true, nil, nil, lace)))
	var wantLace []byte
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			wantLace = append(wantLace, lace(x, y, 0))
		}
	}
	check("an interlaced PNG is one picture in raster order",
		fmt.Sprint(len(laceImgs) == 1 && bytes.Equal(laceImgs[0].plain, wantLace) &&
			!strings.Contains(laceImgs[0].dict, "/SMask")), "true")

	// AND A BACKGROUND IMAGE REACHES THE PAGE AS A TILING PATTERN (D856),
	// §8.7.3's: one cell drawing the picture, the two steps, and the page
	// filling the painting area with it. Until D856 it was FLATTENED into a clip
	// and one `Do` a cell -- four hundred for a 4 by 2 PNG over an 80 by 40 box
	// -- and a lattice denser than 4096 cells was not drawn at all.
	bgPDF := renderImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:80px;height:40px;background-image:url(t.png)}`+
		`</style></head><body><div></div></body></html>`, tinyPNG(4, 2, 0))
	check("a document with a background image is a PDF",
		fmt.Sprint(bytes.HasPrefix(bgPDF, []byte("%PDF-1.7\n%")) &&
			bytes.HasSuffix(bgPDF, []byte("%%EOF\n"))), "true")
	check("and the tile is one tiling pattern",
		fmt.Sprint(bytes.Count(bgPDF, []byte("/PatternType 1 /PaintType 1 "+
			"/TilingType 1"))), "1")
	check("whose cell draws the picture once",
		fmt.Sprint(bytes.Count(bgPDF, []byte("/Im0 Do\n"))), "1")
	// AND OVER THE WHOLE CELL: the cell's stream scales the unit-square picture
	// to 3 by 1.5 points, the matrix an `<img>` of that size gets.
	check("scaled to the cell",
		fmt.Sprint(bytes.Contains(bgPDF, []byte("stream\nq\n3 0 0 1.5 0 0 cm\n"+
			"/Im0 Do\nQ\n"))), "true")
	// 4 by 2 pixels is 3 by 1.5 points, and a repeating tile steps by its size.
	check("over a cell the picture's size, stepping by it",
		fmt.Sprint(bytes.Contains(bgPDF, []byte("/BBox [ 0 0 3 1.5 ] "+
			"/XStep 3 /YStep 1.5 "))), "true")
	// §8.7.3.1's `/Matrix` puts the first cell in the page's default space: the
	// box's top-left corner, flipped -- 825 pixels less its 2, as points.
	check("with its first cell at the box's corner, flipped",
		fmt.Sprint(bytes.Contains(bgPDF, []byte("/Matrix [ 1 0 0 1 0 617.25 ]"))),
		"true")
	check("and the page fills the painting area with it",
		fmt.Sprint(bytes.Contains(bgPDF, []byte("/Pattern cs\n/P0 scn\n"+
			"0 588.75 60 30 re\nf\n"))), "true")
	check("naming it in its own resources",
		fmt.Sprint(bytes.Contains(bgPDF, []byte("/Pattern << /P0 "))), "true")
	check("and the picture is written once",
		fmt.Sprint(bytes.Count(bgPDF, []byte("/Subtype /Image"))), "1")
	// AND A LATTICE DENSER THAN THE OLD CEILING IS DRAWN: a one-pixel tile over a
	// 200 by 100 box is twenty thousand cells, which flattening refused.
	densePDF := renderImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:200px;height:100px;background-image:url(t.png);`+
		`background-size:1px 1px}`+
		`</style></head><body><div></div></body></html>`, tinyPNG(4, 2, 0))
	check("and a lattice of twenty thousand cells is one pattern",
		fmt.Sprint(bytes.Contains(densePDF, []byte("/XStep 0.75 /YStep 0.75 "))),
		"true")
	// AND A NO-REPEAT BACKGROUND IS ONE CELL, which is a tile with a step of
	// nought -- one shape for a consumer to read, whatever the property said.
	oncePDF := renderImg(`<html><head><style>body{margin:0;display:contents}`+
		`div{margin:0;width:80px;height:40px;background-image:url(t.png);`+
		`background-repeat:no-repeat}`+
		`</style></head><body><div></div></body></html>`, tinyPNG(4, 2, 0))
	// A step of nought is a step past the area: 80 pixels, the 4-pixel cell and
	// one layout unit, so the cells either side cannot reach it.
	check("and a no-repeat background steps clear of its area",
		fmt.Sprint(bytes.Contains(oncePDF, []byte("/XStep 63.01171875 "+
			"/YStep 31.51171875 "))), "true")
	// AND A REPLACED PICTURE AND A BACKGROUND ARE TWO ROWS OF ONE TABLE, which is
	// the id-space collision this slice resolved: `<img>` is picture 0 and the
	// background is picture 1, so the file has two XObjects and neither name is
	// used for the other.
	bothPDF := renderImg(`<html><head><style>body{margin:0;display:contents}`+
		`img{display:block;margin:0;width:8px;height:4px}`+
		`div{margin:0;width:8px;height:4px;background-image:url(t.png)}`+
		`</style></head><body><img src=a.png><div></div></body></html>`,
		tinyPNG(4, 2, 0))
	// AND ONE FILE SHOWN TWICE IS ONE XOBJECT NAMED TWICE (D929): this fixture
	// serves the same picture for both URLs, so the file embeds it once and
	// the two names below both point at it.
	check("and a picture and a background of one file are one XObject",
		fmt.Sprint(bytes.Count(bothPDF, []byte("/Subtype /Image"))), "1")
	{
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/p/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			if strings.HasSuffix(u, "t.png") {
				return resources.Outcome{Kind: resources.Found, Bytes: tinyPNG(2, 4, 0)}
			}
			return resources.Outcome{Kind: resources.Found, Bytes: tinyPNG(4, 2, 0)}
		})
		g := nomeapi.New(cfg)
		twoPDF := readable(g.Render(`<html><head><style>body{margin:0;display:contents}`+
			`img{display:block;margin:0;width:8px;height:4px}`+
			`div{margin:0;width:8px;height:4px;background-image:url(t.png)}`+
			`</style></head><body><img src=a.png><img src=b.png><div></div></body></html>`,
			nomeapi.Medium{Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
				Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr()}))
		check("and two different pictures are two, however many elements show them",
			fmt.Sprint(bytes.Count(twoPDF, []byte("/Subtype /Image"))), "2")
	}
	check("named /Im0 and /Im1",
		fmt.Sprint(bytes.Contains(bothPDF, []byte("/Im0 Do\n")) &&
			bytes.Contains(bothPDF, []byte("/Im1 Do\n"))), "true")
	// AND A DOCUMENT WITH NO TEXT CARRIES NO FONT, which is the other half: an
	// empty `keep` is how `pd-file` is told there is none, and five objects for a
	// document of backgrounds would be five objects nothing names.
	check("and a document of backgrounds carries no font",
		fmt.Sprint(bytes.Contains(pdf, []byte("/FontFile2"))), "false")
	// AND ITS RESOURCE DICTIONARY IS EMPTY, which Table 30 requires rather
	// than permits: omitting the entry means `inherit` (D923).
	check("and an empty resource dictionary",
		fmt.Sprint(bytes.Contains(pdf, []byte("/Resources << >>"))), "true")

	// AND A TRANSLUCENT BACKGROUND IS TRANSLUCENT, which until D846 it was not: an
	// `rgba(…, 0.5)` background painted OPAQUE, wrong and visible, because
	// DeviceRGB's `rg` has three operands and the alpha had nowhere to go. It goes
	// to an `/ExtGState` now, applied with `gs` inside a `q`/`Q` bracket.
	halfPDF := render(`<html><head><style>body{margin:0;display:contents}` +
		`p{height:100px;width:200px;margin:0;` +
		`background-color:rgba(255,0,0,0.5)}` +
		`</style></head><body><p>a</p></body></html>`)
	// `rgba(…, 0.5)` is an alpha of 127 or 128 depending on how the parser rounds
	// a half -- so the row asks for a state and for its `/ca`, and not for a name.
	check("a translucent background is drawn under a graphics state",
		fmt.Sprint(bytes.Contains(halfPDF, []byte(" gs\n"))), "true")
	check("inside a save and a restore",
		fmt.Sprint(bytes.Contains(halfPDF, []byte("q\n/A")) &&
			bytes.Contains(halfPDF, []byte("\nQ\n"))), "true")
	check("and the page declares the state it names",
		fmt.Sprint(bytes.Contains(halfPDF, []byte("/ExtGState << /A"))), "true")
	check("with an alpha of about one half",
		fmt.Sprint(bytes.Contains(halfPDF, []byte("/ca 0.49609375")) ||
			bytes.Contains(halfPDF, []byte("/ca 0.5 "))), "true")
	// AND AN OPAQUE BACKGROUND IS UNTOUCHED -- no bracket, no state -- which is
	// the half that says existing pages did not move.
	check("and an opaque background gets no graphics state",
		fmt.Sprint(bytes.Contains(pdf, []byte(" gs\n"))), "false")

	// 15.4's `object` CONDITION, the last of the four a name cannot answer.
	// `An object element that represents an image, plugin, or its content
	// navigable` is a replaced element and `Other object elements are expected to
	// be treated as ordinary elements` -- which is to say they show their
	// FALLBACK CONTENT. So the question is whether the resource ARRIVED, and not
	// what it turned out to be.
	d = engM.Expand(`<html><body><object id=t data=a.png></object>` +
		`<object id=u data=gone.png></object>` +
		`<object id=v></object>` +
		`<object id=w data=notanimage></object></body></html>`)
	d.Resolve(engM)
	check("an object whose data arrived is a replaced element",
		shape(d, engM, "t"), "replaced")
	check("and one whose data did not is an ordinary element, so its fallback shows",
		shape(d, engM, "u"), "ordinary")
	// AN OBJECT NAMING NOTHING REPRESENTS NOTHING, which is the same answer by a
	// different route and is worth its own row: it never reaches the registry at
	// all, so a host that only looked at fetch FAILURES would miss it.
	check("and an object with no data at all is ordinary too",
		shape(d, engM, "v"), "ordinary")
	// AND WHAT THE BYTES WERE IS NOT THE QUESTION. `notanimage` resolves to
	// bytes that are not an image, and 15.4 says `an image, PLUGIN, or its
	// content navigable` -- so it arrived and the object is replaced. A host that
	// reused the image table would have called this one ordinary.
	check("and an object whose data is not an image is still replaced",
		shape(d, engM, "w"), "replaced")
	// AND BEFORE THE PHASE HAS RUN AN OBJECT SAYS NOTHING, so it stays the
	// replaced element it was before there was a question -- the same
	// distinction 15.4.2's second branch needs for an `<img>`.
	dObj := engM.Expand(`<html><body><object id=t data=gone.png></object></body></html>`)
	check("an object whose fetch was never attempted is still replaced",
		shape(dObj, engM, "t"), "replaced")
	dObj.Resolve(engM)
	check("and the same document says otherwise once the phase has run",
		shape(dObj, engM, "t"), "ordinary")

	// AND A RESOLVER THAT SAYS NOT YET LEAVES THE OBJECT REPLACED -- SPEC 5.3
	// rule 8. This row exists because a mutation recording a DEFERRED fetch as
	// an arrival survived: nothing else in this gate defers an object, so the
	// one outcome that may be asked again was going untested. Recording it as
	// absent would make the fallback permanent on a fetch that had not finished.
	cfgDef := nomeapi.NewConfig()
	cfgDef.BaseURL = "https://example.org/i/"
	cfgDef.Resolver("https", func(u string) resources.Outcome {
		return resources.Outcome{Kind: resources.Deferred}
	})
	engDef := nomeapi.New(cfgDef)
	dDef := engDef.Expand(
		`<html><body><object id=t data=a.png></object></body></html>`)
	dDef.Resolve(engDef)
	check("an object whose data is deferred is still replaced",
		shape(dDef, engDef, "t"), "replaced")
	check("and the deferral is counted, so a later round asks again",
		fmt.Sprint(dDef.Deferred()), "1")

	// AND AN OBJECT WITH NO `data` IS NOT A FETCH OF THE BASE URL, which is what
	// the guard is for and what this resolver makes visible: it answers every
	// URL, so without the guard an empty reference would resolve against the base
	// and come back FOUND -- and an `<object>` naming nothing would be a replaced
	// element showing no fallback. A mutation removing the guard survived until
	// this row existed, because the corpus resolver did not serve its own base.
	cfgAll := nomeapi.NewConfig()
	cfgAll.BaseURL = "https://example.org/i/"
	cfgAll.Resolver("https", func(u string) resources.Outcome {
		return resources.Outcome{Kind: resources.Found, Bytes: []byte("anything")}
	})
	engAll := nomeapi.New(cfgAll)
	dAll := engAll.Expand(
		`<html><body><object id=t></object><object id=u data=x></object>` +
			`</body></html>`)
	dAll.Resolve(engAll)
	check("an object with no data is ordinary even when every URL resolves",
		shape(dAll, engAll, "t"), "ordinary")
	check("and one that names something is replaced, so the resolver is answering",
		shape(dAll, engAll, "u"), "replaced")

	// 15.4.2's FIVE BRANCHES, of which FOUR SAY REPLACED. The third is the
	// exception: `an img element that represents some text and the user agent
	// does not expect this to change` is `a NON-REPLACED phrasing element whose
	// content is the text`.
	d = engM.Expand(`<html><body><img id=t src=a.png alt=hello>` +
		`<img id=u src=gone.png alt=hello><img id=v src=gone.png>` +
		`<img id=w src=gone.png alt=""></body></html>`)
	d.Resolve(engM)
	check("an img that resolved is a replaced element though it has alt text",
		shape(d, engM, "t"), "replaced")
	check("and an img that did not resolve and has alt text is not replaced",
		shape(d, engM, "u"), "ordinary")
	// THE FOURTH BRANCH, AND IT IS STILL REPLACED: `a replaced element whose
	// natural dimensions are 0`. This row is what `test/boxtree`'s corpus already
	// said the other way round, and it still says it.
	check("and an img that did not resolve with no alt is still replaced",
		shape(d, engM, "v"), "replaced")
	// AN EMPTY `alt` IS NOT SOME TEXT, which HTML means literally: `alt=""` is how
	// a page says the image is decorative, and a decorative image that failed is
	// not a paragraph of nothing.
	check("and an empty alt is not some text",
		shape(d, engM, "w"), "replaced")

	// AND AN UNATTEMPTED FETCH IS NOT A FAILED ONE, which is 15.4.2's SECOND
	// branch: `an img element that is a key part of the content but ... the image
	// is not available` is still REPLACED. Same markup as the `u` row above and a
	// different answer, and what separates them is whether the phase has RUN --
	// which is why a `Document` carries the fact and not just the images.
	d = engM.Expand(`<html><body><img id=t src=gone.png alt=hello></body></html>`)
	check("an img whose fetch was never attempted is still replaced",
		shape(d, engM, "t"), "replaced")
	d.Resolve(engM)
	check("and the same document says otherwise once the phase has run",
		shape(d, engM, "t"), "ordinary")

	// A `canvas` IS THE ONE CONDITION NO HOST SETTLES, and it is settled the other
	// way: its contents are `the element's bitmap`, a bitmap's only source is
	// script, and nome runs none. So every canvas is an ordinary element however
	// much resolving happened.
	d = engM.Expand(`<html><body><canvas id=t></canvas></body></html>`)
	d.Resolve(engM)
	check("a canvas is an ordinary element whatever resolved",
		shape(d, engM, "t"), "ordinary")

	// AN IMAGE TRAVELS WITH THE DOCUMENT, which SPEC §9.1 asks for in the
	// same breath as the faces and which its first promise requires: a
	// `Document` opens nothing and reads nothing, so one that kept only
	// the intrinsic size would have to FETCH again to paint.
	//
	// TWO ELEMENTS AT ONE URL AND A VALUE AT ANOTHER, so the round trip
	// is asked about both maps and about the sharing at once.
	mcalls = 0
	d = engM.Expand(`<html><head><style>` +
		`p{background-image:url(b.jpg)}</style></head>` +
		`<body><p id=p><img id=t src=a.png><img id=u src=a.png>` +
		`</p></body></html>`)
	d.Resolve(engM)
	iText := d.Marshal()
	iBack, iErr := nomeapi.Unmarshal(iText)
	if iErr != nil {
		check("an image survives the round trip", iErr.Error(), "no error")
	} else {
		sizeOf := func(doc *nomeapi.Document, id string) string {
			w, h, ok := doc.ImageOf(byID(doc, id))
			return fmt.Sprintf("%d %d %v", w, h, ok)
		}
		// Against the ORIGINAL's answer, not against a re-serialization:
		// two bundles that both dropped every image agree perfectly.
		check("an image survives the round trip",
			sizeOf(iBack, "t")+" | "+sizeOf(iBack, "u"),
			sizeOf(d, "t")+" | "+sizeOf(d, "u"))
		check("and it was a real answer to survive",
			sizeOf(d, "t"), "7 11 true")
		// SPEC §5.3 RULE 7 SURVIVES THE BUNDLE. Two elements at one URL
		// are one image, and a round trip that handed each its own copy
		// would undo the rule the resolve phase exists to keep --
		// invisibly, because both copies hold the same numbers.
		check("and two elements at one URL are still one image",
			fmt.Sprint(iBack.SameImage(byID(iBack, "t"), byID(iBack, "u"))),
			"true")
		check("a value's image survives too",
			fmt.Sprint(imageInOf(iBack, "p")), fmt.Sprint(imageInOf(d, "p")))
		check("and that was a real answer as well",
			fmt.Sprint(imageInOf(d, "p")), "64 32 true")
		// AND THE ENCODED BYTES ARE THERE, which is the half a size
		// cannot stand in for: painting needs them and fetching again
		// is what being self-contained rules out.
		check("and the encoded bytes came with it",
			fmt.Sprint(len(iBack.ImageBytes(byID(iBack, "t")))),
			fmt.Sprint(len(d.ImageBytes(byID(d, "t")))))
		check("and there were bytes to come",
			fmt.Sprint(len(d.ImageBytes(byID(d, "t"))) > 0), "true")
	}

	// --- srcset and <picture>: WHICH image, before any of the rest
	pcalls := map[string]int{}
	cfgP := nomeapi.NewConfig()
	cfgP.BaseURL = "https://example.org/i/"
	cfgP.Resolver("https", func(u string) resources.Outcome {
		pcalls[u]++
		switch u {
		case "https://example.org/i/one.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(8, 12)}
		case "https://example.org/i/two.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(16, 24)}
		case "https://example.org/i/wide.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(30, 10)}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engP := nomeapi.New(cfgP)
	cfgP2 := nomeapi.NewConfig()
	cfgP2.BaseURL = cfgP.BaseURL
	cfgP2.DevicePixelRatio = 2 * srcset.SsOne()
	cfgP2.Resolver("https", func(u string) resources.Outcome {
		pcalls[u]++
		switch u {
		case "https://example.org/i/one.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(8, 12)}
		case "https://example.org/i/two.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(16, 24)}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engP2 := nomeapi.New(cfgP2)

	srcsetDoc := `<html><body>` +
		`<img id=t srcset="one.png 1x, two.png 2x"></body></html>`
	pcalls = map[string]int{}
	d = engP.Expand(srcsetDoc)
	d.Resolve(engP)
	check("a one-times device takes the one-times candidate",
		fmt.Sprint(pcalls["https://example.org/i/one.png"]), "1")
	w, h, _ = d.ImageOf(byID(d, "t"))
	check("at its own size", fmt.Sprintf("%d %d", w, h), "8 12")

	// AND A TWO-TIMES PICTURE IS HALF THE SIZE IT MEASURES, which is what
	// the descriptor MEANS: sizing a box from the header alone would draw
	// every high-density image at twice the width the page asked for.
	pcalls = map[string]int{}
	d = engP2.Expand(srcsetDoc)
	d.Resolve(engP2)
	check("a two-times device takes the two-times candidate",
		fmt.Sprint(pcalls["https://example.org/i/two.png"]), "1")
	w, h, _ = d.ImageOf(byID(d, "t"))
	check("and it is half the size it measures",
		fmt.Sprintf("%d %d", w, h), "8 12")

	// THE `src` IS A CANDIDATE AT ONE TIMES, which is HTML's own rule and
	// is what stops `srcset="two.png 2x"` preferring the big picture on a
	// device that wants the small one.
	pcalls = map[string]int{}
	d = engP.Expand(`<html><body>` +
		`<img id=t src=one.png srcset="two.png 2x"></body></html>`)
	d.Resolve(engP)
	check("the `src` is a candidate at one times",
		fmt.Sprint(pcalls["https://example.org/i/one.png"]), "1")

	// AND NOT WHEN THE SET ALREADY HAS ONE, which is the other half of the
	// rule: `src` is the fallback and not a second entry.
	pcalls = map[string]int{}
	d = engP.Expand(`<html><body>` +
		`<img id=t src=wide.png srcset="one.png 1x, two.png 2x">` +
		`</body></html>`)
	d.Resolve(engP)
	check("and not when the set already has one",
		fmt.Sprint(pcalls["https://example.org/i/wide.png"]), "0")

	// `<picture>`: THE `<source>`s COME FIRST AND THE `<img>` IS THE
	// FALLBACK, which is the whole of what the element is for.
	pcalls = map[string]int{}
	d = engP.Expand(`<html><body><picture>` +
		`<source srcset="wide.png">` +
		`<img id=t src=one.png></picture></body></html>`)
	d.Resolve(engP)
	check("a `<source>` beats the `<img>` it sits before",
		fmt.Sprint(pcalls["https://example.org/i/wide.png"]), "1")

	// A `type` THIS BUILD CANNOT READ IS HOW A PAGE SAYS "SKIP ME", and it
	// is decided WITHOUT fetching -- the attribute is the page's own
	// statement about the file.
	pcalls = map[string]int{}
	d = engP.Expand(`<html><body><picture>` +
		`<source type="image/avif" srcset="wide.png">` +
		`<img id=t src=one.png></picture></body></html>`)
	d.Resolve(engP)
	check("a type this build cannot read is skipped, and not fetched",
		fmt.Sprintf("%d %d", pcalls["https://example.org/i/wide.png"],
			pcalls["https://example.org/i/one.png"]), "0 1")

	// AND A `media` THAT DOES NOT MATCH IS SKIPPED TOO -- against the
	// document's medium, which for nome is `print`.
	pcalls = map[string]int{}
	d = engP.Expand(`<html><body><picture>` +
		`<source media="(min-width: 5000px)" srcset="wide.png">` +
		`<source media="(min-width: 100px)" srcset="two.png">` +
		`<img id=t src=one.png></picture></body></html>`)
	d.Resolve(engP)
	check("the first `<source>` whose media matches is the one",
		fmt.Sprintf("%d %d", pcalls["https://example.org/i/wide.png"],
			pcalls["https://example.org/i/two.png"]), "0 1")

	// A `<source>` AFTER THE `<img>` IS NOT ONE, which is what "before"
	// means: `<picture>` is read in order and the `<img>` ends it.
	pcalls = map[string]int{}
	d = engP.Expand(`<html><body><picture>` +
		`<img id=t src=one.png><source srcset="wide.png">` +
		`</picture></body></html>`)
	d.Resolve(engP)
	check("a `<source>` after the `<img>` is not one",
		fmt.Sprint(pcalls["https://example.org/i/wide.png"]), "0")

	// --- `sizes`: what a `w` descriptor is really divided by
	//
	// THE VIEWPORT IS 800 CSS PIXELS, so `800w` is one times and `1600w`
	// is two. A `sizes` of `400px` halves the width the picture will be
	// drawn at, which DOUBLES every candidate's density -- so the same
	// list answers differently.
	scalls2 := map[string]int{}
	cfgZ := nomeapi.NewConfig()
	cfgZ.BaseURL = "https://example.org/i/"
	cfgZ.Resolver("https", func(u string) resources.Outcome {
		scalls2[u]++
		return resources.Outcome{Kind: resources.Found, Bytes: onePNG(4, 4)}
	})
	engZ := nomeapi.New(cfgZ)
	sized := func(sizes string) string {
		scalls2 = map[string]int{}
		attr := ""
		if sizes != "" {
			attr = ` sizes="` + sizes + `"`
		}
		dd := engZ.Expand(`<html><body><img id=t` + attr +
			` srcset="small.png 400w, big.png 800w"></body></html>`)
		dd.Resolve(engZ)
		for _, u := range []string{"small.png", "big.png"} {
			if scalls2["https://example.org/i/"+u] > 0 {
				return u
			}
		}
		return "none"
	}
	check("with no `sizes` the source size is the viewport",
		sized(""), "big.png")
	check("and a `sizes` that narrows it takes the smaller picture",
		sized("400px"), "small.png")
	// THE FIRST ENTRY WHOSE CONDITION MATCHES, and the last has none --
	// which is the whole of the grammar. THE TWO ROWS MEASURE OPPOSITE
	// HALVES and their numbers are chosen so that each one FAILS if its
	// half is got wrong: the first entry here is the one that must be
	// SKIPPED, so its width is the one that would answer differently.
	check("a condition that does not match is skipped",
		sized("(min-width: 5000px) 4000px, 400px"), "small.png")
	check("and the first one that does is the one used",
		sized("(min-width: 100px) 400px, 4000px"), "small.png")
	// A `calc()` GOES THROUGH THE SAME DOOR as a plain length.
	check("a `calc()` is a source size too",
		sized("calc(100vw - 600px)"), "small.png")
	// AND A COMMA INSIDE A FUNCTION SEPARATES NOTHING, which is what the
	// depth is for: `clamp(…, …, …)` holds two of them. THE MIDDLE
	// ARGUMENT IS THE TRAP -- a splitter with no depth would answer
	// `50vw`, which is 400 and a different picture from the 1000 the
	// clamp actually is.
	check("a comma inside a function separates nothing",
		sized("clamp(1000px, 50vw, 4000px)"), "big.png")
	// `sizes="auto"` IS NOT A LENGTH, so no entry matches and the viewport
	// is what is left -- which is the right answer for a print engine,
	// because the attribute is a lazy-loading hint and nothing here loads
	// lazily.
	check("`sizes=auto` falls back to the viewport", sized("auto"), "big.png")

	// --- a CSS image: the same phase and a different walk
	//
	// NOTHING IN THE DOM MENTIONS IT. `background-image: url(a.png)` is a
	// VALUE, so the walk that finds it is over the cascade's answers and
	// not over the elements -- which is why the cascade has to have run
	// before it, and why a linked sheet's images are reached at all.
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: url(a.png) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	w, h, ok = d.ImageIn(byID(d, "t"), "background-image", 0)
	check("a CSS image is fetched and read",
		fmt.Sprintf("%d %d %v", w, h, ok), "7 11 true")

	// A LIST, because `background-image` takes one and each layer is its
	// own image -- a walk that stopped at the first `url()` would size the
	// second layer from the first.
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: url(a.png), url("b.jpg") }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	w, h, _ = d.ImageIn(byID(d, "t"), "background-image", 1)
	check("and the second layer is the second image",
		fmt.Sprintf("%d %d", w, h), "64 32")

	// A BARE STRING IS NOT A URL outside an `@import`, which is the one
	// place CSS says it is. `content: "a.png"` is text.
	scalls := 0
	cfgS := nomeapi.NewConfig()
	cfgS.BaseURL = "https://example.org/i/"
	cfgS.Resolver("https", func(u string) resources.Outcome {
		scalls++
		return resources.Outcome{Kind: resources.Found, Bytes: onePNG(3, 4)}
	})
	engS := nomeapi.New(cfgS)
	d = engS.Expand(`<html><head><style>` +
		`p { content: "a.png" }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engS)
	check("a bare string in a value is not a URL", fmt.Sprint(scalls), "0")

	// AND A `var()` DELIVERS ONE, which is why the walk asks the resolver
	// rather than reading the declaration: `url(a.png)` is nowhere in the
	// text of the declaration that names the image.
	d = engM.Expand(`<html><head><style>` +
		`p { --bg: url(a.png); background-image: var(--bg) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	w, h, ok = d.ImageIn(byID(d, "t"), "background-image", 0)
	check("a `var()` delivers an image too",
		fmt.Sprintf("%d %d %v", w, h, ok), "7 11 true")

	// AN INHERITED ONE COUNTS. `list-style-image` inherits, so the child
	// has the image although no declaration on it names one -- which is
	// what the second pass over every element is for.
	d = engM.Expand(`<html><head><style>` +
		`ul { list-style-image: url(a.png) }` +
		`</style></head><body><ul><li id=t>hi</li></ul></body></html>`)
	d.Resolve(engM)
	w, h, ok = d.ImageIn(byID(d, "t"), "list-style-image", 0)
	check("an inherited image is the child's image too",
		fmt.Sprintf("%d %d %v", w, h, ok), "7 11 true")

	// THE QUOTED FORM IS A `<url>` TOO, and it had never been one: a
	// `url("a.png")` is a FUNCTION token, a string and a `)`, and the
	// terminal matcher refused anything that was not a single token -- so
	// `values/url-function` was written for this case and could not be
	// reached. css-values §4.2 writes `<url> = <url-token> | url(<string>)`.
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: url("a.png") }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	w, h, ok = d.ImageIn(byID(d, "t"), "background-image", 0)
	check("a quoted `url(\"…\")` is an image",
		fmt.Sprintf("%d %d %v", w, h, ok), "7 11 true")
	// AND ITS BODY IS ONE STRING. nome has no url modifiers, so a body
	// that is anything else is refused rather than kept and unresolvable.
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: url("a.png" x) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	check("and a body that is not one string is not a url",
		d.Value(byID(d, "t"), "background-image"), "none")

	// A URL IN A STYLESHEET IS RELATIVE TO THE STYLESHEET (css-values
	// §4.2), which is a different base from the document's whenever the
	// sheet is not beside it. `css/theme.css` naming `cat.png` means
	// `css/cat.png`, and resolving it against the document would ask for
	// `cat.png` -- a URL nothing serves, and a failure with no symptom but
	// a missing image.
	bcalls := map[string]int{}
	cfgB := nomeapi.NewConfig()
	cfgB.BaseURL = "https://example.org/i/"
	cfgB.Resolver("https", func(u string) resources.Outcome {
		bcalls[u]++
		switch u {
		case "https://example.org/i/css/theme.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte(`@import "more.css";` +
					`p { background-image: url(cat.png) }`)}
		case "https://example.org/i/css/more.css":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte(`p { list-style-image: url(dog.png) }`)}
		case "https://example.org/i/css/cat.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(5, 6)}
		case "https://example.org/i/css/dog.png":
			return resources.Outcome{Kind: resources.Found, Bytes: onePNG(9, 8)}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engB := nomeapi.New(cfgB)
	d = engB.Expand(`<html><head>` +
		`<link rel=stylesheet href=css/theme.css>` +
		`</head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engB)
	w, h, ok = d.ImageIn(byID(d, "t"), "background-image", 0)
	check("a sheet's image is relative to the sheet",
		fmt.Sprintf("%d %d %v", w, h, ok), "5 6 true")
	// AND SO IS AN `@import`, which is the same rule about the same kind
	// of reference and was resolving against the document too.
	check("and so is an `@import` it names",
		fmt.Sprint(bcalls["https://example.org/i/css/more.css"]), "1")
	// AND THE IMPORT'S OWN IMAGE IS RELATIVE TO THE IMPORT, one level
	// further down: `css/more.css` names `dog.png`, not `css/theme.css`.
	w, h, ok = d.ImageIn(byID(d, "t"), "list-style-image", 0)
	check("and an imported sheet's image is relative to the import",
		fmt.Sprintf("%d %d %v", w, h, ok), "9 8 true")

	// --- `image-set()`: the same choice, inside a value
	//
	// A FUNCTION IS ONE IMAGE AND CHOOSES ITSELF, so the options it did
	// not take are never fetched -- which is the whole reason a page
	// writes one instead of listing them.
	mcalls = 0
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: image-set("a.png" 1x, "b.jpg" 2x) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	check("an `image-set()` fetches only the option it takes",
		fmt.Sprintf("%d %d", mcalls,
			pngOrJpeg(d, byID(d, "t"), "background-image")), "1 7")

	// AND AN ESCAPE IN AN OPTION IS DECODED, which is the same rule
	// D556 gave `@import` and a plain `url()`: `"a\\2e png"` names
	// `a.png`. The option is a STRING here rather than a url token, so
	// this is the other spelling of the same reference.
	mcalls = 0
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: image-set("a\2e png" 1x, "b.jpg" 2x) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	check("a CSS escape in an `image-set()` option is decoded",
		fmt.Sprintf("%d %d", mcalls,
			pngOrJpeg(d, byID(d, "t"), "background-image")), "1 7")

	// AND IT IS ONE LAYER, not one per option: `image-set(…), url(…)` is
	// two images, and the second is the second.
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: image-set("a.png" 1x), url(b.jpg) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	w, h, _ = d.ImageIn(byID(d, "t"), "background-image", 1)
	check("an `image-set()` counts as one image and not as its options",
		fmt.Sprintf("%d %d", w, h), "64 32")

	// A TWO-TIMES OPTION IS HALF THE SIZE IT MEASURES, for the reason a
	// `2x` descriptor is: the density is what the number means.
	d = engP2.Expand(`<html><head><style>` +
		`p { background-image: image-set(url(one.png) 1x, url(two.png) 2x) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engP2)
	w, h, ok = d.ImageIn(byID(d, "t"), "background-image", 0)
	check("and a two-times option is half the size it measures",
		fmt.Sprintf("%d %d %v", w, h, ok), "8 12 true")

	// A `type()` THIS BUILD CANNOT READ IS DROPPED BEFORE CHOOSING, so a
	// page that offers an AVIF first and a PNG second gets the PNG rather
	// than nothing -- and the AVIF is never asked for.
	mcalls = 0
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: image-set(url(nope.avif) type("image/avif"),` +
		` url(a.png) type("image/png")) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	w, h, ok = d.ImageIn(byID(d, "t"), "background-image", 0)
	check("a type this build cannot read is dropped before choosing",
		fmt.Sprintf("%d %d %v %d", w, h, ok, mcalls), "7 11 true 1")

	// AND AN `image-set()` OF BARE STRINGS HOLDS NO `url()` ANYWHERE, so
	// the pass that decides which properties are worth walking has to know
	// about the function as well.
	d = engM.Expand(`<html><head><style>` +
		`p { border-image-source: image-set("a.png" 1x) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	w, h, ok = d.ImageIn(byID(d, "t"), "border-image-source", 0)
	check("a property whose only image is an `image-set()` is still walked",
		fmt.Sprintf("%d %d %v", w, h, ok), "7 11 true")

	// AND RULE 7 ACROSS THE TWO WALKS: an `<img>` and a `background-image`
	// at one URL are one fetch, because the cache is by resolved URL and
	// not by which walk asked.
	mcalls = 0
	d = engM.Expand(`<html><head><style>` +
		`p { background-image: url(a.png) }` +
		`</style></head><body><img src=a.png><p id=t>hi</p></body></html>`)
	d.Resolve(engM)
	check("an `<img>` and a CSS image at one URL are one fetch",
		fmt.Sprint(mcalls), "1")

	// --- fonts: the closure SPEC §2.1 asks for
	//
	// A FONT IS ITS BYTES AND AN IMAGE IS TWO NUMBERS, which is the one
	// place the two walks differ: stage 2 can size a replaced element from
	// an intrinsic width, and it cannot lay a line out without `hmtx`.
	fcalls := map[string]int{}
	cfgF := nomeapi.NewConfig()
	cfgF.BaseURL = "https://example.org/f/"
	cfgF.Resolver("https", func(u string) resources.Outcome {
		fcalls[u]++
		switch u {
		case "https://example.org/f/subset.woff2", "https://example.org/f/LatinCollection.woff2":
			b, err := os.ReadFile(filepath.Join(os.Args[1], "..", "woff2", func() string {
				if strings.HasSuffix(u, "LatinCollection.woff2") {
					return "LatinCollection.woff2"
				}
				return "SubsetLatin.woff2"
			}()))
			if err != nil {
				panic(err)
			}
			return resources.Outcome{Kind: resources.Found, Bytes: b}
		case "https://example.org/f/a.ttf", "https://example.org/f/b.ttf":
			return resources.Outcome{Kind: resources.Found, Bytes: oneSfnt(1000)}
		case "https://example.org/f/half.ttf":
			return resources.Outcome{Kind: resources.Found, Bytes: oneSfnt(2048)}
		case "https://example.org/f/notafont":
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("hello there")}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	engF := nomeapi.New(cfgF)

	faces := func(doc *nomeapi.Document) string {
		var out []string
		for i := 0; i < doc.FaceCount(); i++ {
			fam, upem, kind := doc.FaceAt(i)
			if strings.Contains(fam, "nome-bundled ") {
				continue
			}
			out = append(out, fmt.Sprintf("%s %d %s", fam, upem, kind))
		}
		return strings.Join(out, " | ")
	}

	authoredCount := func(doc *nomeapi.Document) int {
		n := 0
		for i := 0; i < doc.FaceCount(); i++ {
			fam, _, _ := doc.FaceAt(i)
			if !strings.Contains(fam, "nome-bundled ") {
				n++
			}
		}
		return n
	}
	bundledDoc := engF.Expand(`<p>Deterministic bundled text</p>`)
	bundledDoc.Resolve(engF)
	check("bundled fonts: complete UA suite without an author face", fmt.Sprint(bundledDoc.FaceCount()), "14")
	check("bundled fonts: authored set is empty without an author face", fmt.Sprint(authoredCount(bundledDoc)), "0")

	fcalls = map[string]int{}
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme; src: url(a.ttf) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("the resolve phase fills the font set", faces(d), "Acme 1000 sfnt")

	d = engF.Expand(`<style>@font-face{font-family:Web;src:url(subset.woff2) format("woff2")}</style><p style="font-family:Web">AV café</p>`)
	d.Resolve(engF)
	check("WOFF2 format hint reaches the kin font pipeline", faces(d), "Web 2048 woff2")
	{
		webHTML := `<html lang="en"><head><title>Web fonts</title><style>@font-face{font-family:Web;src:url(subset.woff2) format("woff2")}body{font:16px Web}</style></head><body><p>AV café</p></body></html>`
		webPDF := inflated(engF.Render(webHTML, nomeapi.Medium{Inline: 25600, FirstRoom: 25600, NextRoom: 25600}))
		for _, marker := range []string{"/FontFile2", "/ToUnicode", "/CIDToGIDMap /Identity"} {
			check("WOFF2 rendered font carries "+marker, fmt.Sprint(bytes.Contains(webPDF, []byte(marker))), "true")
		}
		m := regexp.MustCompile(`/Length1 (\d+)`).FindSubmatch(webPDF)
		size := 0
		if m != nil {
			size, _ = strconv.Atoi(string(m[1]))
		}
		check("WOFF2 program is subset after decoding", fmt.Sprint(size > 0 && size < 26524), "true")
		cfgF.Setting("conformance", "PDF/A-2a")
		cfgF.Setting("pdf-ua", "yes")
		profiled := nomeapi.New(cfgF).Render(webHTML, nomeapi.Medium{Inline: 25600, FirstRoom: 25600, NextRoom: 25600})
		p := inflated(profiled)
		check("WOFF2 participates in tagged/profile output", fmt.Sprint(bytes.Contains(p, []byte("/StructTreeRoot")) && bytes.Contains(p, []byte("/ToUnicode")) && bytes.Contains(p, []byte("/OutputIntent"))), "true")
		cfgF.Setting("conformance", "none")
		cfgF.Setting("pdf-ua", "no")
		nomeapi.New(cfgF)
	}

	d = engF.Expand(`<style>@font-face{font-family:Collection;src:url(LatinCollection.woff2) format("woff2")}</style><p>AV</p>`)
	d.Resolve(engF)
	check("WOFF2 collection first member enters the face table", faces(d), "Collection 2048 woff2")
	d = engF.Expand(`<style>@font-face{font-family:Sniffed;src:url(subset.woff2)}</style><p>AV</p>`)
	d.Resolve(engF)
	check("WOFF2 without a format hint is sniffed", faces(d), "Sniffed 2048 woff2")
	d = engF.Expand(`<style>@font-face{font-family:Fallback;src:url(notafont) format("woff2"),url(subset.woff2) format("woff2")}</style><p>AV</p>`)
	d.Resolve(engF)
	check("WOFF2 invalid bytes fall through to the next source", faces(d), "Fallback 2048 woff2")

	// THE `format()` HINT PRUNES BEFORE THE FETCH, which is the whole of
	// what it is for -- and an unknown format is pruned before I/O.
	fcalls = map[string]int{}
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme;` +
		` src: url(gone.font) format("unknown"), url(a.ttf) format("truetype") }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("a format this build cannot decode is skipped without fetching",
		fmt.Sprintf("%d %s", fcalls["https://example.org/f/gone.font"],
			faces(d)), "0 Acme 1000 sfnt")

	// THE FIRST SOURCE THAT WORKS WINS AND THE REST ARE NOT FETCHED, which
	// is what a `src` LIST is: a preference order.
	fcalls = map[string]int{}
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme; src: url(a.ttf), url(b.ttf) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("the first source that works wins, and the rest are not fetched",
		fmt.Sprint(fcalls["https://example.org/f/b.ttf"]), "0")

	// AND ONE THAT FAILS DOES NOT END THE LIST -- neither a fetch that
	// does not resolve nor bytes that are not a font.
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme;` +
		` src: url(gone.ttf), url(notafont), url(half.ttf) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("a source that fails does not end the list",
		faces(d), "Acme 2048 sfnt")

	// A `local()` IS SKIPPED, which is a stated gap and not a silent one:
	// it names a face the SYSTEM has, and nome has no system font source.
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme; src: local(Whatever), url(a.ttf) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("a `local()` is skipped and the url after it is used",
		faces(d), "Acme 1000 sfnt")

	// A FACE WHOSE EVERY SOURCE FAILS IS NOT A FACE, which is a different
	// answer from one that was never declared.
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme; src: url(gone.ttf) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("a face whose every source fails is not a face",
		fmt.Sprint(authoredCount(d)), "0")

	// AND RULE 7: two faces at one URL unwrap it once.
	fcalls = map[string]int{}
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: One; src: url(a.ttf) }` +
		`@font-face { font-family: Two; src: url(a.ttf) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("two faces at one URL are one fetch",
		fmt.Sprintf("%d %s", fcalls["https://example.org/f/a.ttf"], faces(d)),
		"1 One 1000 sfnt | Two 1000 sfnt")

	// A FACE TRAVELS WITH THE DOCUMENT, which SPEC §5 asks for so that a
	// serialized document renders on a machine that does not have the
	// font -- and re-deriving one would mean fetching its `src` again,
	// which is exactly what that machine may not be able to do.
	//
	// The bytes are summed rather than compared whole because what is
	// under test is that they ARRIVED, and a sum that matches on the
	// wrong bytes is a narrower accident than a length that matches.
	sumOf := func(doc *nomeapi.Document, i int) string {
		b := doc.FaceBytes(i)
		sum := 0
		for _, by := range b {
			sum = sum*31 + int(by)
		}
		return fmt.Sprintf("%d/%d", len(b), sum)
	}
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: One; src: url(a.ttf) }` +
		`@font-face { font-family: Two; src: url(half.ttf) }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	fText := d.Marshal()
	fBack, fErr := nomeapi.Unmarshal(fText)
	if fErr != nil {
		check("a face survives the round trip", fErr.Error(), "no error")
	} else {
		// THE FACE LIST IS COMPARED AGAINST THE ORIGINAL'S and not
		// against a re-serialization: two bundles that both dropped
		// every face would agree with each other.
		check("a face survives the round trip",
			faces(fBack), faces(d))
		check("and so do its bytes",
			sumOf(fBack, 0)+" "+sumOf(fBack, 1),
			sumOf(d, 0)+" "+sumOf(d, 1))
		// And the faces are really there, so that an engine which made
		// none could not pass the two rows above by agreeing with
		// itself about nothing.
		check("and there were two of them to survive",
			fmt.Sprintf("%d %d", authoredCount(d), authoredCount(fBack)), "2 2")
	}

	// `font-display` IS INERT, and these rows are what "degenerate" means
	// stated as something that can be measured rather than asserted. All
	// five values name points on a TIMELINE -- a block period, a swap
	// period -- and nome has no timeline: every source is fetched before
	// the resolve phase ends and nothing paints until it has.
	// BEFORE the `src` AND AFTER IT, because the hazard an unread
	// descriptor carries is not that it is read wrongly but that a walk
	// STOPS at it: a reader that gave up on the first name it did not
	// know would lose the `src` that came after.
	unread := func(rule string) string {
		fcalls = map[string]int{}
		d := engF.Expand(`<html><head><style>` + rule +
			`</style></head><body><p id=t>hi</p></body></html>`)
		d.Resolve(engF)
		return fmt.Sprintf("%d %s",
			fcalls["https://example.org/f/a.ttf"], faces(d))
	}
	// The answer is written out rather than compared against a rule
	// WITHOUT the descriptor: two runs of one engine agree with each
	// other whatever the engine does, so that comparison would stay
	// green under the very bug this row exists to catch.
	check("a `font-display` changes neither the face nor the fetch",
		unread(`@font-face { font-family: Acme; src: url(a.ttf);`+
			` font-display: swap }`)+" / "+
			unread(`@font-face { font-display: swap;`+
				` font-family: Acme; src: url(a.ttf) }`),
		"1 Acme 1000 sfnt / 1 Acme 1000 sfnt")

	// AND THE FIVE ARE INDISTINGUISHABLE FROM EACH OTHER, which is the
	// half the row above does not cover: inert against ABSENT is not the
	// same claim as inert against every other spelling.
	five := ""
	for _, v := range []string{"auto", "block", "swap", "fallback", "optional"} {
		d = engF.Expand(`<html><head><style>` +
			`@font-face { font-family: Acme; src: url(a.ttf);` +
			` font-display: ` + v + ` }` +
			`</style></head><body><p id=t>hi</p></body></html>`)
		d.Resolve(engF)
		five += faces(d) + ";"
	}
	check("the five `font-display` values are one answer", five,
		strings.Repeat("Acme 1000 sfnt;", 5))

	// AND `block` DOES NOT BLOCK, which is where the degeneracy is NOT
	// simply "everything behaves as `block`": an infinite block period
	// would leave the text invisible for ever. A face nome could not
	// fetch is no face, and the element falls back -- which is what
	// `optional` describes, not what `block` does.
	// Both halves, because "no face" alone is what an engine that made
	// no faces at all would also say.
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme; src: url(gone.ttf);` +
		` font-display: block }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	gone := authoredCount(d)
	d = engF.Expand(`<html><head><style>` +
		`@font-face { font-family: Acme; src: url(a.ttf);` +
		` font-display: block }` +
		`</style></head><body><p id=t>hi</p></body></html>`)
	d.Resolve(engF)
	check("a `block` face that never arrives still falls back",
		fmt.Sprintf("%d | %s", gone, faces(d)), "0 | Acme 1000 sfnt")

	// --- a config is copied, so an engine does not change under an embedder
	cfg3 := nomeapi.NewConfig()
	cfg3.Expander("x-a", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>one</i>"}
	})
	eng3 := nomeapi.New(cfg3)
	// REPLACING one and ADDING one, because they fail differently: the
	// replacement is caught by `byName` being snapshotted, and the addition
	// only by the expander SLICE being copied -- which is what the registry
	// comment is built from, so an uncopied config would record an expander
	// the engine does not have.
	cfg3.Expander("x-a", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>two</i>"}
	})
	cfg3.Expander("x-b", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>bee</i>"}
	})
	d = eng3.Expand(`<html><body><x-a id=t></x-a><x-b id=u></x-b></body></html>`)
	check("an engine holds the config it was built from",
		firstText(d, byID(d, "t")), "one")
	check("and an expander added after it is not in it",
		firstText(d, byID(d, "u")), "")

	// --- the version token, which is the part a shared slice would corrupt
	cfg4 := nomeapi.NewConfig()
	cfg4.Expander("x-v", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>v</i>"}
	}, "v1")
	eng4 := nomeapi.New(cfg4)
	// REPLACING the same name in the config after the engine was built. The
	// func is shielded by the engine's own map; the TOKEN is not, and it
	// reaches the document through the registry comment -- which is what
	// SPEC 2.0.1's staleness rule compares.
	cfg4.Expander("x-v", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<i>v</i>"}
	}, "v2")
	d = eng4.Expand(`<html><body><x-v></x-v></body></html>`)
	check("the recorded token is the one the engine was built with",
		d.RegistryComment(), "nome:registry x-v@v1")

	// --- `ctx.acquire` and the Provider: SPEC §2.0.2's dependency
	// --- injection for expanders, and the lifecycle that makes it safe
	// --- rather than a leak waiting to happen.
	var log []string
	prov := &recordingProvider{log: &log}
	cfgAq1 := nomeapi.NewConfig()
	cfgAq1.Provider(prov)
	cfgAq1.Expander("x-one", func(c *nomeapi.Context) nomeapi.Answer {
		got := c.Acquire("greeting", 7)
		return nomeapi.Answer{Children: fmt.Sprint(got)}
	})
	engAq1 := nomeapi.New(cfgAq1)
	d = engAq1.Expand(`<html><body><x-one></x-one></body></html>`)
	check("an expander reaches the provider",
		strings.TrimSpace(d.ChildText(byID2(d, "x-one"))), "greeting/7")
	// THE OPTIONS ARE OPAQUE AND ARRIVE UNCHANGED, which is the line SPEC
	// draws around them: nome carries them and never looks inside.
	check("and the key and options arrive as given",
		strings.Join(log, " "), "acquire greeting 7 release greeting/7")

	// EVERY ACQUISITION IS RELEASED IN REVERSE ORDER when the run ends,
	// which is not the same as "released": two acquisitions released in
	// the order they were made would pass a test that only counted them.
	log = nil
	cfgAq2 := nomeapi.NewConfig()
	cfgAq2.Provider(prov)
	cfgAq2.Expander("x-two", func(c *nomeapi.Context) nomeapi.Answer {
		c.Acquire("a", nil)
		c.Acquire("b", nil)
		return nomeapi.Answer{Children: "ok"}
	})
	engAq2 := nomeapi.New(cfgAq2)
	engAq2.Expand(`<html><body><x-two></x-two></body></html>`)
	check("every acquisition is released in reverse order",
		strings.Join(log, " "),
		"acquire a <nil> acquire b <nil> release b/<nil> release a/<nil>")

	// AND A SECOND RELEASE IS A NO-OP rather than an error, so an
	// expander that releases early is not released again by the sweep.
	log = nil
	cfgAq3 := nomeapi.NewConfig()
	cfgAq3.Provider(prov)
	cfgAq3.Expander("x-three", func(c *nomeapi.Context) nomeapi.Answer {
		t := c.Acquire("a", nil)
		c.Release(t)
		c.Release(t)
		return nomeapi.Answer{Children: "ok"}
	})
	engAq3 := nomeapi.New(cfgAq3)
	engAq3.Expand(`<html><body><x-three></x-three></body></html>`)
	check("a released thing is not released again by the sweep",
		strings.Join(log, " "), "acquire a <nil> release a/<nil>")

	// AN EXPANDER THAT ASKS WITH NO PROVIDER REGISTERED gets nil and not
	// a failure: a component asking for something this embedder does not
	// supply is not an error.
	cfgAq4 := nomeapi.NewConfig()
	cfgAq4.Expander("x-four", func(c *nomeapi.Context) nomeapi.Answer {
		// The word rather than the value: `fmt.Sprint(nil)` is `<nil>`,
		// which is ANGLE BRACKETS and parses as a tag, so the row would
		// read empty for a reason that had nothing to do with acquire.
		if c.Acquire("a", nil) == nil {
			return nomeapi.Answer{Children: "none"}
		}
		return nomeapi.Answer{Children: "something"}
	})
	engAq4 := nomeapi.New(cfgAq4)
	d = engAq4.Expand(`<html><body><x-four></x-four></body></html>`)
	check("with no provider an acquire answers nothing, and is not an error",
		strings.TrimSpace(d.ChildText(byID2(d, "x-four"))), "none")

	// AND THE SWEEP RUNS WHEN THE RUN ENDS IN AN ERROR, which is the half
	// that makes this a lifecycle rather than a convention. An expander
	// that panics is the only error a run has here.
	log = nil
	cfgAq5 := nomeapi.NewConfig()
	cfgAq5.Provider(prov)
	cfgAq5.Expander("x-five", func(c *nomeapi.Context) nomeapi.Answer {
		c.Acquire("a", nil)
		panic("an expander that fails")
	})
	engAq5 := nomeapi.New(cfgAq5)
	func() {
		defer func() { recover() }()
		engAq5.Expand(`<html><body><x-five></x-five></body></html>`)
	}()
	check("a run that ends in an error still releases",
		strings.Join(log, " "), "acquire a <nil> release a/<nil>")

	// --- `ctx.expand`, `ctx.live` and the disconnection result shape,
	// --- SPEC §2.0.2's `{ outcome, state, live }`.
	find := func(d *nomeapi.Document, tag string) int32 { return byID2(d, tag) }

	// FORCING RUNS THE CALLEE TO COMPLETION BEFORE THE REQUESTER RESUMES,
	// and its recorded state comes back with the outcome.
	cfgX1 := nomeapi.NewConfig()
	cfgX1.Expander("x-outer", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "outer", State: "OS"}
	})
	cfgX1.Expander("x-inner", func(c *nomeapi.Context) nomeapi.Answer {
		r := c.Expand(find(c.Document(), "x-sib"))
		return nomeapi.Answer{Children: fmt.Sprintf("%v/%q/%v/%v",
			r.Outcome, r.State, r.HasState, r.Live)}
	})
	cfgX1.Expander("x-sib", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "sib", State: "SS"}
	})
	engX1 := nomeapi.New(cfgX1)
	d = engX1.Expand(`<html><body><x-inner></x-inner>` +
		`<x-sib></x-sib></body></html>`)
	check("`ctx.expand` forces a sibling and answers its state",
		strings.TrimSpace(d.ChildText(find(d, "x-inner"))),
		`expanded/"SS"/true/true`)

	// THE FOUR OUTCOMES, each from a node that really is that case.
	cfgX2 := nomeapi.NewConfig()
	var outcomes []string
	cfgX2.Expander("x-ask", func(c *nomeapi.Context) nomeapi.Answer {
		doc := c.Document()
		for _, tag := range []string{"x-done", "x-none", "div"} {
			outcomes = append(outcomes,
				fmt.Sprint(c.Expand(find(doc, tag)).Outcome))
		}
		return nomeapi.Answer{Children: "ok"}
	})
	cfgX2.Expander("x-done", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "done"}
	})
	engX2 := nomeapi.New(cfgX2)
	engX2.Expand(`<html><body><x-done></x-done><x-ask></x-ask>` +
		`<x-none></x-none><div id=d></div></body></html>`)
	check("the outcomes tell already-expanded, no-expander and not-custom apart",
		strings.Join(outcomes, " "),
		"already-expanded no-expander not-custom")

	// AN ELEMENT ITS PARENT ORPHANED NEVER RUNS, which is the measurable
	// half of disconnection and the reason SPEC calls `live: false`
	// nearly unreachable. Outermost-first means the parent's rewrite has
	// already happened by the time the walk would reach the child, and
	// the walk starts from the ROOT each time, so a detached subtree is
	// not somewhere it can go.
	//
	// The counter is what says so. Checking only the parent's text would
	// pass just as well if the child had run and written nothing.
	ran := 0
	cfgX3 := nomeapi.NewConfig()
	cfgX3.Expander("x-parent", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "<b>replaced</b>"}
	})
	cfgX3.Expander("x-child", func(c *nomeapi.Context) nomeapi.Answer {
		ran++
		return nomeapi.Answer{Children: "SHOULD NOT BE HERE"}
	})
	engX3 := nomeapi.New(cfgX3)
	d = engX3.Expand(`<html><body><x-parent><x-child></x-child>` +
		`</x-parent></body></html>`)
	check("an element its parent orphaned never runs",
		fmt.Sprintf("%d %s", ran,
			strings.TrimSpace(d.ChildText(find(d, "x-parent")))),
		"0 replaced")
	// AND ONE THE PARENT KEPT DOES RUN, so the row above is not passing
	// because `x-child` is never reached under any parent at all.
	ran = 0
	cfgX3b := nomeapi.NewConfig()
	cfgX3b.Expander("x-parent", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Shadow: "<slot></slot>"}
	})
	cfgX3b.Expander("x-child", func(c *nomeapi.Context) nomeapi.Answer {
		ran++
		return nomeapi.Answer{Children: "here"}
	})
	engX3b := nomeapi.New(cfgX3b)
	engX3b.Expand(`<html><body><x-parent><x-child></x-child>` +
		`</x-parent></body></html>`)
	check("and one the parent kept does run", fmt.Sprint(ran), "1")

	// `ctx.live()` ON AN ELEMENT THAT IS STILL THERE, so that the row
	// above is not passing because `Live` is always false.
	var sawLive string
	cfgX4 := nomeapi.NewConfig()
	cfgX4.Expander("x-alive", func(c *nomeapi.Context) nomeapi.Answer {
		sawLive = fmt.Sprint(c.Live())
		return nomeapi.Answer{Children: "ok"}
	})
	engX4 := nomeapi.New(cfgX4)
	engX4.Expand(`<html><body><x-alive></x-alive></body></html>`)
	check("`ctx.live` is true for an element still in the tree", sawLive, "true")

	// A CYCLE IS REFUSED AND NAMES THE PATH -- an error rather than an
	// outcome, because a refusal an expander cannot tell from a success
	// is not a refusal.
	cfgX5 := nomeapi.NewConfig()
	cfgX5.Expander("x-loop", func(c *nomeapi.Context) nomeapi.Answer {
		c.Expand(c.Element())
		return nomeapi.Answer{Children: "unreachable"}
	})
	engX5 := nomeapi.New(cfgX5)
	cycleSaid := ""
	func() {
		defer func() {
			if v := recover(); v != nil {
				cycleSaid = fmt.Sprint(v)
			}
		}()
		engX5.Expand(`<html><body><x-loop></x-loop></body></html>`)
	}()
	check("a cycle is refused and names the path",
		fmt.Sprint(strings.Contains(cycleSaid, "<x-loop> -> <x-loop>"),
			strings.Contains(cycleSaid, "refused rather than broken")),
		"true true")

	// --- `ctx.state` and `ctx.resource`, the last two of SPEC §2.0.2's
	// --- ten context operations.
	//
	// `ctx.state` FORCES, which is what makes it different from reading
	// the annotation: a component asking a sibling what it decided wants
	// the decision, not whichever of the two the walk reached first. The
	// asker is written BEFORE the callee in the document, so a read that
	// did not force would find nothing.
	cfgSt1 := nomeapi.NewConfig()
	cfgSt1.Expander("x-asks", func(c *nomeapi.Context) nomeapi.Answer {
		v, ok := c.State(find(c.Document(), "x-holds"))
		return nomeapi.Answer{Children: fmt.Sprintf("%q/%v", v, ok)}
	})
	cfgSt1.Expander("x-holds", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "held", State: "DECIDED"}
	})
	engSt1 := nomeapi.New(cfgSt1)
	d = engSt1.Expand(`<html><body><x-asks></x-asks>` +
		`<x-holds></x-holds></body></html>`)
	check("`ctx.state` forces the callee and answers what it recorded",
		strings.TrimSpace(d.ChildText(find(d, "x-asks"))), `"DECIDED"/true`)

	// ABSENT IS NOT EMPTY: an expander that recorded nothing and one that
	// recorded the empty string are different facts, and the string alone
	// cannot tell them apart.
	cfgSt1t2 := nomeapi.NewConfig()
	cfgSt1t2.Expander("x-asks", func(c *nomeapi.Context) nomeapi.Answer {
		v, ok := c.State(find(c.Document(), "x-holds"))
		return nomeapi.Answer{Children: fmt.Sprintf("%q/%v", v, ok)}
	})
	cfgSt1t2.Expander("x-holds", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "held"}
	})
	engSt1t2 := nomeapi.New(cfgSt1t2)
	d = engSt1t2.Expand(`<html><body><x-asks></x-asks>` +
		`<x-holds></x-holds></body></html>`)
	check("and a callee that recorded nothing is not one that recorded \"\"",
		strings.TrimSpace(d.ChildText(find(d, "x-asks"))), `""/false`)

	// `ctx.resource` GOES THROUGH THE CONTEXT, which is SPEC §2.0.2's
	// fourth point: an expander performs no I/O of its own so that
	// caching and determinism hold. The reference is resolved against the
	// DOCUMENT'S base (SPEC §5.3 rule 3), so an expander writes the same
	// relative reference the markup around it would.
	rcalls := map[string]int{}
	cfgRs := nomeapi.NewConfig()
	cfgRs.BaseURL = "https://example.org/a/"
	cfgRs.Resolver("https", func(u string) resources.Outcome {
		rcalls[u]++
		if u == "https://example.org/a/data.txt" {
			return resources.Outcome{Kind: resources.Found,
				Bytes: []byte("hello")}
		}
		return resources.Outcome{Kind: resources.Absent}
	})
	cfgRs.Expander("x-reads", func(c *nomeapi.Context) nomeapi.Answer {
		b, ok := c.Resource("data.txt")
		_, gone := c.Resource("missing.txt")
		return nomeapi.Answer{Children: fmt.Sprintf("%s/%v/%v",
			string(b), ok, gone)}
	})
	engRs := nomeapi.New(cfgRs)
	d = engRs.Expand(`<html><body><x-reads></x-reads></body></html>`)
	check("`ctx.resource` resolves against the document's base",
		strings.TrimSpace(d.ChildText(find(d, "x-reads"))),
		"hello/true/false")
	check("and the resolver saw the resolved URL",
		fmt.Sprint(rcalls["https://example.org/a/data.txt"]), "1")

	// --- `:defined` and the registry comment, SPEC §2.0.1.
	//
	// THE CASCADE USED TO BE HANDED AN EMPTY REGISTRY, so every custom
	// element answered undefined however it was registered, and
	// `x-card:not(:defined)` matched a card the engine had just expanded
	// -- the exact opposite of what SPEC calls the whole point of the
	// idiom. Nothing gated it, because nothing asked.
	defSheet := `<style>x-card:not(:defined){color:red}` +
		`x-card:defined{color:green}p{color:blue}</style>`
	cfgD1 := nomeapi.NewConfig()
	cfgD1.Expander("x-card", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "card"}
	})
	engD1 := nomeapi.New(cfgD1)
	d = engD1.Expand(`<html><head>` + defSheet + `</head><body>` +
		`<x-card id=c></x-card><x-other id=o></x-other>` +
		`<p id=p>hi</p></body></html>`)
	check("a registered custom element is `:defined`",
		d.Value(byID(d, "c"), "color"), "green")

	cfgD2 := nomeapi.NewConfig()
	cfgD2.Expander("x-nothing", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "n"}
	})
	engD2 := nomeapi.New(cfgD2)
	d = engD2.Expand(`<html><head>` + defSheet + `</head><body>` +
		`<x-card id=c></x-card><p id=p>hi</p></body></html>`)
	check("and one nothing registered is not",
		d.Value(byID(d, "c"), "color"), "red")
	// ABSENCE IS MEANINGFUL ONLY IF PRESENCE IS: an ordinary element is
	// defined and always was, so this row is what stops the two above
	// from passing on an engine that called everything undefined.
	check("a plain element is defined whatever is registered",
		d.Value(byID(d, "p"), "color"), "blue")

	// THE LIST IS UNIONED WITH WHAT THE READING ENGINE HAS REGISTERED. A
	// document some earlier pass expanded records what was defined then,
	// and a second engine with no expander for the tag must still see it
	// as defined -- absence is meaningful, so losing the record is a
	// visible change in rendering.
	engD3 := nomeapi.New(nomeapi.NewConfig())
	d = engD3.Expand(`<!--nome:registry x-card--><html><head>` + defSheet +
		`</head><body><x-card id=c></x-card>` +
		`<x-other id=o></x-other></body></html>`)
	check("a tag the document records is `:defined` to an engine that has none",
		d.Value(byID(d, "c"), "color"), "green")
	check("and one neither of them names is still not",
		d.Value(byID(d, "o"), "color"), "canvastext")

	// TWO REGISTRY COMMENTS IS AN ERROR NAMING BOTH, rather than a silent
	// first-wins: two of them is two engines disagreeing about what the
	// document was expanded under, and there is no answer to pick.
	twoSaid := ""
	func() {
		defer func() {
			if v := recover(); v != nil {
				twoSaid = fmt.Sprint(v)
			}
		}()
		engD3.Expand(`<!--nome:registry x-card-->` +
			`<!--nome:registry x-tabs--><html><body>hi</body></html>`)
	}()
	check("two registry comments are refused, naming both",
		fmt.Sprint(strings.Contains(twoSaid, "x-card"),
			strings.Contains(twoSaid, "x-tabs")), "true true")

	// --- STALENESS END TO END, which SPEC §2.0.1 is entirely about and
	// --- which nothing had ever asked the assembled engine.
	//
	// `bb annot` gates `decide`'s table against registries it builds
	// itself, and the engine gate had no row at the seam -- so `Expand`
	// prepending its own registry comment, and `was` then being read back
	// from THAT rather than from the document's, went unnoticed. The
	// token matched itself and nothing was ever stale.
	preExpanded := func(tok string) string {
		return `<!--nome:registry x-card` + tok + `--><html><body>` +
			`<x-card id=c><!--nome:expanded-->OLD</x-card></body></html>`
	}
	staleWith := func(recorded, registered string) string {
		cfg := nomeapi.NewConfig()
		fn := func(c *nomeapi.Context) nomeapi.Answer {
			return nomeapi.Answer{Children: "NEW"}
		}
		if registered == "" {
			cfg.Expander("x-card", fn)
		} else {
			cfg.Expander("x-card", fn, registered)
		}
		doc := nomeapi.New(cfg).Expand(preExpanded(recorded))
		return strings.TrimSpace(doc.ChildText(byID(doc, "c")))
	}
	check("a document whose recorded token matches is not re-expanded",
		staleWith("@v1", "v1"), "OLD")
	check("and one whose token differs is",
		staleWith("@v1", "v2"), "NEW")
	// NO TOKEN IS ITSELF A TOKEN VALUE (SPEC §2.0.1), so it cannot equal
	// one -- both directions.
	check("a recorded no-token against a registered token is stale",
		staleWith("", "v1"), "NEW")
	check("and a recorded token against a registered no-token is too",
		staleWith("@v1", ""), "NEW")

	// AND THE DOCUMENT COMES OUT WITH ONE RECORD, not two. The engine's
	// replaces the document's rather than sitting in front of it --
	// leaving both would make every re-expansion produce a document SPEC
	// calls an error.
	cfgRec := nomeapi.NewConfig()
	cfgRec.Expander("x-card", func(c *nomeapi.Context) nomeapi.Answer {
		return nomeapi.Answer{Children: "NEW"}
	}, "v2")
	dRec := nomeapi.New(cfgRec).Expand(preExpanded("@v1"))
	check("the engine's record replaces the document's, and there is one",
		fmt.Sprintf("%d %s", dRec.RegistryCount(), dRec.RegistryComment()),
		"1 nome:registry x-card@v2")

	// --- THE MEDIUM THE ENGINE DESCRIBES, which had described four
	// --- features out of thirty-eight and left the rest reading ZERO --
	// --- a VALUE, where `media/feature-truth` says absent is -1.
	mediaSays := func(query string) string {
		cfg := nomeapi.NewConfig()
		cfg.ViewportWidth, cfg.ViewportHeight = 800*64, 600*64
		cfg.DevicePixelRatio = 2 * srcset.SsOne()
		doc := nomeapi.New(cfg).Expand(
			`<html><head><style>p{color:red}@media ` + query +
				`{p{color:green}}</style></head>` +
				`<body><p id=t>hi</p></body></html>`)
		return doc.Value(byID(doc, "t"), "color")
	}
	check("the medium's width and height are the config's",
		mediaSays("(min-width: 500px)")+" "+mediaSays("(max-width: 100px)"),
		"green red")
	check("and nome is a print medium",
		mediaSays("print")+" "+mediaSays("screen"), "green red")
	// DERIVED FROM WIDTH AND HEIGHT, and an engine that answered
	// `portrait` for an 800x600 page while answering 800 for its width
	// would be disagreeing with itself.
	check("orientation follows the viewport",
		mediaSays("(orientation: landscape)")+" "+
			mediaSays("(orientation: portrait)"), "green red")
	check("and so does the aspect ratio",
		mediaSays("(min-aspect-ratio: 1/1)")+" "+
			mediaSays("(min-aspect-ratio: 2/1)"), "green red")
	// ONE CONFIG VALUE, ONE ANSWER: `DevicePixelRatio` is what `srcset`
	// and `image-set()` choose against, and `(resolution)` had disagreed
	// with them -- a two-times config picked the 2x image and answered
	// false to `(min-resolution: 2dppx)`.
	check("the resolution is the config's device pixel ratio",
		mediaSays("(min-resolution: 2dppx)")+" "+
			mediaSays("(min-resolution: 3dppx)"), "green red")
	// FACTS ABOUT THE ENGINE, each of which reads wrong as zero: a
	// boolean zero says a colour engine is monochrome, and a keyword
	// zero is whatever the spec happened to list first.
	check("a colour engine is not monochrome",
		mediaSays("(color)")+" "+mediaSays("(monochrome)"), "green red")
	check("and it runs no script",
		mediaSays("(scripting: none)")+" "+
			mediaSays("(scripting: enabled)"), "green red")
	check("a page is paged",
		mediaSays("(overflow-block: paged)")+" "+
			mediaSays("(overflow-block: scroll)"), "green red")
	// AND A FEATURE NOME HAS NO ANSWER FOR IS ABSENT, not zero. `scan`
	// applies to tv; every test against it is false, which is the example
	// `feature-truth`'s own comment uses.
	check("a feature nome cannot answer is absent rather than zero",
		mediaSays("(scan: interlace)")+" "+mediaSays("(scan: progressive)"),
		"red red")

	// --- QUIRKS MODE, which HTML's rendering section makes five blocks of
	// --- CSS conditional on -- and which `nome.tree` had been deciding
	// --- into a parser state cell every caller threw away.
	quirksOf := func(src, id, prop string) string {
		doc := nomeapi.New(nomeapi.NewConfig()).Expand(src)
		return doc.Value(byID(doc, id), prop)
	}
	const qBody = `<body><li id=bare>x</li><form id=f></form>` +
		`<img id=i align=left><b><table id=tb></table></b></body>`
	std := `<!DOCTYPE html><html>` + qBody + `</html>`
	qks := `<html>` + qBody + `</html>`
	check("a doctype-less document is in quirks mode and a doctype is not",
		fmt.Sprint(nomeapi.New(nomeapi.NewConfig()).Expand(qks).Quirks(),
			nomeapi.New(nomeapi.NewConfig()).Expand(std).Quirks()),
		"true false")
	// --- CSS Logical: the ENGINE resolves a logical name to a physical one
	//
	// `bb absolute` runs its own cascade, so it proves the fold and not the
	// engine. This asks `Document.Value`, which is the engine's own answer.
	// D561.
	logicalOf := func(css, prop string) string {
		doc := nomeapi.New(nomeapi.NewConfig()).Expand(
			`<html><head><style>` + css + `</style></head>` +
				`<body><div id=a><p id=c>t</p></div></body></html>`)
		return doc.Value(byID(doc, "c"), prop)
	}
	check("the engine resolves a logical property to a physical one",
		logicalOf(`#c { margin-block-start: 5px }`, "margin-top"), "5px")
	// CSS Logical 4.1: the LATER declaration wins, both ways round.
	check("a later logical declaration beats an earlier physical one",
		logicalOf(`#c { margin-top: 1px; margin-block-start: 5px }`,
			"margin-top"), "5px")
	check("a later physical declaration beats an earlier logical one",
		logicalOf(`#c { margin-block-start: 5px; margin-top: 1px }`,
			"margin-top"), "1px")
	// AND THE MODE IS THE ELEMENT'S OWN, inherited from an ancestor here --
	// in `vertical-rl` the block start is the right edge.
	check("an inherited vertical mode sends the block start to the right",
		logicalOf(`#a { writing-mode: vertical-rl } `+
			`#c { margin-block-start: 5px }`, "margin-right"), "5px")

	// --- the `style` attribute: CSS Cascading 5 §6.1 step 3
	//
	// `cascade/cc-inline` was written, proved by eleven rows of
	// `test/cascade`, and called by NO host until D569. These ask the
	// engine through `Document.Value`.
	inlineOf := func(body, prop string) string {
		doc := nomeapi.New(nomeapi.NewConfig()).Expand(
			`<html><head><style>#c { color: green }</style></head><body>` +
				body + `</body></html>`)
		return doc.Value(byID(doc, "c"), prop)
	}
	check("a style attribute applies",
		inlineOf(`<p id=c style="color: red">t</p>`, "color"), "red")
	// AND IT BEATS A RULE OF THE SAME ORIGIN, which is the tier: an inline
	// declaration wins on the style BIT and never on specificity, so an
	// `#id` rule loses to it.
	check("and it beats an id rule of the same origin",
		inlineOf(`<p id=c style="color: red">t</p>`, "color"), "red")
	// BUT LOSES TO AN IMPORTANT ONE, because importance reverses the tier.
	inlineWith := func(head, body, prop string) string {
		doc := nomeapi.New(nomeapi.NewConfig()).Expand(
			`<html><head><style>` + head + `</style></head><body>` +
				body + `</body></html>`)
		return doc.Value(byID(doc, "c"), prop)
	}
	check("but loses to an important rule",
		inlineWith(`#c { color: green !important }`,
			`<p id=c style="color: red">t</p>`, "color"), "green")
	// AND AN IMPORTANT INLINE DECLARATION BEATS ONE, because importance
	// reverses the tier order as well as the origin order.
	check("and an important inline declaration beats an important rule",
		inlineWith(`#c { color: green !important }`,
			`<p id=c style="color: red !important">t</p>`, "color"), "red")
	// AND AN INVALID DECLARATION IS STILL INVALID in an attribute: the same
	// validity pass every sheet gets, so `1s` is no more a width here.
	check("an attribute is not where an invalid declaration becomes valid",
		inlineOf(`<p id=c style="width: 1s">t</p>`, "width"), "auto")

	// EACH ROW IS THE SAME DOCUMENT TWICE, differing only by the doctype,
	// so what it measures is the sheet and not the markup.
	check("the quirks sheet gives a form its bottom margin",
		quirksOf(qks, "f", "margin-block-end")+" / "+
			quirksOf(std, "f", "margin-block-end"), "1em / 0")
	check("and a bare list item its inside marker",
		quirksOf(qks, "bare", "list-style-position")+" / "+
			quirksOf(std, "bare", "list-style-position"),
		"inside / outside")
	// THE `table` BLOCK IS THE BIGGEST OF THE FIVE, seven declarations,
	// and what it does is stop a table INHERITING: in quirks a table
	// inside a `<b>` is not bold, because the block sets `font-weight`
	// back to its initial value.
	check("and stops a table inheriting its parent's weight",
		quirksOf(qks, "tb", "font-weight")+" / "+
			quirksOf(std, "tb", "font-weight"), "normal / bolder")
	check("and an aligned image its margin",
		quirksOf(qks, "i", "margin-right")+" / "+
			quirksOf(std, "i", "margin-right"), "3px / 0")

	// --- PRESENTATIONAL HINTS, six blocks the generator had declined as
	// --- "an attribute-to-declaration mapping per element and not a
	// --- stylesheet at all". Every one of them is a stylesheet: the
	// --- blocks are ordinary attribute selectors, and what made them
	// --- different was the CASCADE POSITION, not the mechanism.
	hintDoc := func(author string) string {
		return `<!DOCTYPE html><html><head><style>` + author +
			`</style></head><body><img id=i align=left>` +
			`<pre id=p wrap>x</pre><ol id=o type=a></ol>` +
			`<br id=b clear=all></body></html>`
	}
	hintOf := func(author, id, prop string) string {
		doc := nomeapi.New(nomeapi.NewConfig()).Expand(hintDoc(author))
		return doc.Value(byID(doc, id), prop)
	}
	check("an attribute that is a presentational hint applies",
		hintOf("", "i", "float")+" "+hintOf("", "p", "white-space-collapse")+" "+
			hintOf("", "p", "text-wrap-mode")+" "+
			hintOf("", "o", "list-style-type")+" "+hintOf("", "b", "clear"),
		"left preserve wrap lower-alpha both")
	// AND `white-space` IS A SHORTHAND (D869), which mdn's data never said:
	// its four keywords each set both longhands, per css-text-4 §3's table,
	// and the rest is a `||` of the two.
	wsOf := func(css string) string {
		doc := nomeapi.New(nomeapi.NewConfig()).Expand(
			`<!DOCTYPE html><html><body><div style="white-space:pre"><p id=p style="` +
				css + `">x</p></div></body></html>`)
		el := byID(doc, "p")
		return doc.Value(el, "white-space-collapse") + " " + doc.Value(el, "text-wrap-mode")
	}
	for _, c := range [][2]string{
		{"white-space:normal", "collapse wrap"},
		{"white-space:pre", "preserve nowrap"},
		{"white-space:pre-wrap", "preserve wrap"},
		{"white-space:pre-line", "preserve-breaks wrap"},
		{"white-space:nowrap", "collapse nowrap"},
		{"white-space:break-spaces", "break-spaces wrap"},
		{"white-space:nowrap preserve", "preserve nowrap"},
		{"white-space:PRE-LINE", "preserve-breaks wrap"},
		{"white-space:inherit", "preserve nowrap"},
	} {
		check("white-space is a shorthand: "+c[0], wsOf(c[0]), c[1])
	}
	check("and its longhands take it as their own",
		fmt.Sprint(linesOf(`<p style="white-space:preserve nowrap">ab`+"\n"+`cd</p>`)), "2")
	// AND THE AUTHOR BEATS IT, which is the whole of "author-level
	// zero-specificity": the hint is in the author origin, so origin
	// cannot decide it, and `:where()` makes its specificity zero.
	check("and an author rule beats it",
		hintOf("img{float:none}", "i", "float"), "none")
	// A `*` SELECTOR IS SPECIFICITY ZERO TOO, so this is the row that
	// says the hint is losing on ORDER rather than on specificity alone
	// -- and it is the row a UA-origin hint sheet would still pass, so
	// it is not the one that pins the origin.
	check("and so does an author rule of specificity zero",
		hintOf("*{float:none}", "i", "float"), "none")
	// THE ORIGIN IS PINNED HERE. An `!important` UA rule outranks a
	// normal author declaration, so a hint sitting at `or-ua` would
	// still lose above -- but an author's own `!important` would then
	// be unable to lose to a later author rule the way the cascade
	// intends. What tells the two apart is a USER sheet: normal author
	// beats normal user, and normal user beats normal UA.
	cfgH := nomeapi.NewConfig()
	cfgH.Sheet("img{float:right}", 1)
	dH := nomeapi.New(cfgH).Expand(hintDoc(""))
	check("a hint outranks a user sheet, which a UA-origin one would not",
		dH.Value(byID(dH, "i"), "float"), "left")
	// AND AN ELEMENT WITHOUT THE ATTRIBUTE GETS NOTHING, so the rows
	// above are not passing on a sheet that styles every image.
	dN := nomeapi.New(nomeapi.NewConfig()).Expand(
		`<!DOCTYPE html><html><body><img id=i></body></html>`)
	check("and an element without the attribute is untouched",
		dN.Value(byID(dN, "i"), "float"), "none")

	// --- THE ISO-8859-8 BLOCK, the last of the conditional sheets. That
	// --- encoding is VISUAL-ORDER HEBREW: the bytes are already in
	// --- display order, so the bidi algorithm must not reorder them a
	// --- second time, and the block overrides it everywhere except in
	// --- the form controls a user types into.
	bidiOf := func(enc, id string) string {
		cfg := nomeapi.NewConfig()
		cfg.Encoding = enc
		doc := nomeapi.New(cfg).Expand(
			`<!DOCTYPE html><html><body><p id=p>x</p>` +
				`<textarea id=t></textarea></body></html>`)
		return doc.Value(byID(doc, id), "unicode-bidi")
	}
	check("an ISO-8859-8 document overrides the bidi algorithm",
		bidiOf("ISO-8859-8", "p"), "bidi-override")
	// `isolate` IS WHAT THE UA SHEET ALREADY GIVES A `<p>`, which is the
	// value the block overrides -- so this row is the override happening
	// and not merely a difference from `normal`.
	check("and a UTF-8 one keeps the sheet's isolate",
		bidiOf("UTF-8", "p")+" "+bidiOf("", "p"), "isolate isolate")
	// EXCEPT WHERE A USER TYPES, which is the second rule in the block
	// and the one that says this is not a blanket override.
	check("and a textarea is left alone even there",
		bidiOf("ISO-8859-8", "t"), "normal")
	// THE NAME IS COMPARED ASCII-CASE-INSENSITIVELY, as every other name
	// in CSS is -- and it is the CANONICAL name, not a label: resolving
	// `visual` or `iso-ir-138` to this one is a table that belongs with
	// whoever decoded the bytes.
	check("the encoding name is compared without case",
		bidiOf("iso-8859-8", "p")+" "+bidiOf("visual", "p"),
		"bidi-override isolate")

	// --- GENERATED CONTENT, which is P3.19's `who fills pgen outside a gate`
	// (D774). `bb boxtree`'s corpus states the resolved content in fields of
	// its own, because that harness has no cascade; this asks the ENGINE, so
	// what is under test is the walk that turns a `content` declaration into a
	// box and the text node its characters are in.
	//
	// THE ANSWER IS READ THE WAY `bt-build` READS IT -- three cells of the
	// `pgen` row, and the text through the NODE the third one names, because
	// that is how every text box finds its characters (D735).
	gen := func(css, id, which string) string {
		cfg := nomeapi.NewConfig().Sheet(css, cascade.OrAuthor())
		g := nomeapi.New(cfg)
		doc := g.Expand(`<html><body><div id=outer><p id=p>t</p>` +
			`</div></body></html>`)
		el := byID(doc, id)
		pgen := doc.Generated(g)
		slot := boxtree.PgBefore()
		if which == "after" {
			slot = boxtree.PgAfter()
		}
		base := el*boxtree.PgStride() + slot*boxtree.PgSize()
		outer := port.CellsAt(pgen, base)
		if outer == display.OtNone() {
			return "no box"
		}
		txt := ""
		if nd := port.CellsAt(pgen, base+2) - 1; nd >= 0 {
			at := dom.NodeAt(doc.Nodes, nd, dom.NfStart())
			span := dom.NodeAt(doc.Nodes, nd, dom.NfSpan())
			for i := at; i < at+span; i++ {
				txt += string(rune(port.CellsAt(doc.Text, i)))
			}
		}
		return fmt.Sprintf("%d/%d %q", outer, port.CellsAt(pgen, base+1), txt)
	}
	inlineFlow := fmt.Sprintf("%d/%d", display.OtInline(), display.ItFlow())
	check("a ::before with content generates an inline box over its text",
		gen(`p::before { content: "x" }`, "p", "before"),
		inlineFlow+` "x"`)
	check("and a ::after is its own slot",
		gen(`p::before { content: "b" } p::after { content: "a" }`, "p",
			"after"),
		inlineFlow+` "a"`)
	// NOTHING DECLARED IS NO BOX, and so is `normal`: css-content-3 says
	// `normal` computes to `none` on these two pseudo-elements, which is why
	// every element in every document does not have two empty boxes.
	check("an element with no rule for one has no box",
		gen(`div::before { content: "d" }`, "p", "before"), "no box")
	check("and `normal` is `none` on a pseudo-element",
		gen(`p::before { content: normal }`, "p", "before"), "no box")
	check("and `none` says the same out loud",
		gen(`p::before { content: none }`, "p", "before"), "no box")
	// TWO STRINGS ARE ONE BOX, because a `<content-list>` is a list of items
	// and the box holds their characters -- not a box each.
	check("two string items are one box's text",
		gen(`p::before { content: "a" "b" }`, "p", "before"),
		inlineFlow+` "ab"`)
	// AND AN ESCAPE IS A CHARACTER. CSS Syntax decodes an escape when it
	// tokenises, so what the box holds is the em dash and not six bytes --
	// and the space that TERMINATES the escape is not part of the string.
	check("a string's escapes are decoded",
		gen(`p::before { content: "\2014 " }`, "p", "before"),
		inlineFlow+" \"—\"")
	// THE ALT TEXT IS NOT THE CONTENT: §1's value is a content list and then
	// an alt list after a solidus, and the second half is P5.13's `/Alt`.
	check("the alt text is not in the box",
		gen(`p::before { content: "x" / "alt" }`, "p", "before"),
		inlineFlow+` "x"`)
	// AND THE DISPLAY IS THE PSEUDO-ELEMENT'S OWN, which is what makes a
	// generated box a block when it says so.
	check("a generated box takes its own display",
		gen(`p::before { content: "x"; display: block }`, "p", "before"),
		fmt.Sprintf("%d/%d \"x\"", display.OtBlock(), display.ItFlow()))
	// A COUNTER NOBODY INSTANTIATED IS 0 (HK.5, D1115): css-lists-3 4.4.2,
	// `if there is not currently a counter of the given name on the element,
	// the element instantiates a new counter of the given name with a
	// starting value of 0` -- and a counter is a string, so it joins the run
	// between the two. This row said `ab` while counters were not resolved.
	check("a counter nobody made is 0, in the strings' run",
		gen(`p::before { content: "a" counter(c) "b" }`, "p", "before"),
		inlineFlow+` "a0b"`)

	// --- AND COUNTERS, QUOTES AND attr() (D1115), css-content-3 2 and
	// css-lists-3 4 and 8: each slot's text read through its chain of nodes.
	// `which` is `before`, `after`, `self` or `marker`.
	gtext := func(css, body string, asks ...string) string {
		cfgG := nomeapi.NewConfig().Sheet(css, cascade.OrAuthor())
		g := nomeapi.New(cfgG)
		doc := g.Expand(`<html><body>` + body + `</body></html>`)
		pgen := doc.Generated(g)
		var out []string
		for _, ask := range asks {
			parts := strings.SplitN(ask, ":", 2)
			el := byID(doc, parts[0])
			slot := map[string]int32{"before": boxtree.PgBefore(),
				"after": boxtree.PgAfter(), "self": boxtree.PgSelf(),
				"marker": boxtree.PgMarker()}[parts[1]]
			base := el*boxtree.PgStride() + slot*boxtree.PgSize()
			txt := ""
			for nd := port.CellsAt(pgen, base+2) - 1; nd >= 0; nd =
				dom.NodeAt(doc.Nodes, nd, dom.NfNext()) {
				at := dom.NodeAt(doc.Nodes, nd, dom.NfStart())
				span := dom.NodeAt(doc.Nodes, nd, dom.NfSpan())
				for i := at; i < at+span; i++ {
					txt += string(rune(port.CellsAt(doc.Text, i)))
				}
			}
			out = append(out, fmt.Sprintf("%q", txt))
		}
		return strings.Join(out, " ")
	}
	check("leader: generated string reaches the chain",
		gtext(`p::before{content:leader(space) "b"}`, `<p id=a>x</p>`, "a:before"), `" b"`)
	// css-counter-styles-3 6: symbols() makes an anonymous custom counter style.
	check("marker: symbols numeric is a custom counter style",
		gtext(`li{list-style-type:symbols(numeric "a" "b")}`,
			`<ol><li id=a>x</li><li id=b>x</li></ol>`, "a:marker", "b:marker"),
		`"b " "ba "`)
	// A `::before` IS ITS ELEMENT'S FIRST CHILD AND ITS OWN COUNTER
	// PROPERTIES ACT THERE, which is how a heading numbers itself.
	secs := `body{counter-reset:s}h2::before{counter-increment:s;content:counter(s) ". "}`
	check("counter: a ::before's own counter-increment numbers it",
		gtext(secs, `<h2 id=a>x</h2><h2 id=b>y</h2>`, "a:before", "b:before"),
		`"1. " "2. "`)
	check("counter: in the style it names",
		gtext(`body{counter-reset:s 3}h2::before{counter-increment:s;content:counter(s, upper-roman)}`,
			`<h2 id=a>x</h2>`, "a:before"), `"IV"`)
	check("counter: and `none` as the style writes nothing",
		gtext(`p::before{content:"[" counter(s, none) "]"}`, `<p id=a>x</p>`,
			"a:before"), `"[]"`)
	// AN `::after` IS THE LAST CHILD: it reads the counter after every
	// descendant has counted, where the `::before` reads it before.
	nsec := `section{counter-reset:n}p{counter-increment:n}` +
		`section::before{content:counter(n)}section::after{content:counter(n)}`
	check("counter: an ::after reads it after the descendants, a ::before before",
		gtext(nsec, `<section id=s><p>a</p><p>b</p><p>c</p></section>`,
			"s:before", "s:after"), `"0" "3"`)
	// `counters()` JOINS EVERY COUNTER OF THE NAME IN SCOPE, OUTERMOST FIRST,
	// and a nested `counter-reset` makes a new one inside the old.
	nestc := `ol{counter-reset:item}li{counter-increment:item}` +
		`li::marker{content:counters(item, ".") " "}`
	check("counters: every level, outermost first",
		gtext(nestc, `<ol><li id=a>x<ol><li id=b>y</li><li id=c>z</li></ol></li><li id=d>w</li></ol>`,
			"a:marker", "c:marker", "d:marker"), `"1 " "1.2 " "2 "`)
	check("counter: list-item in a ::before is the item's number",
		gtext(`li::before{content:counter(list-item) ":"}`,
			`<ol><li>x</li><li id=b>y</li></ol>`, "b:before"), `"2:"`)
	// THE QUOTE DEPTH RUNS OVER THE DOCUMENT IN TREE ORDER (2.4.2): the inner
	// `q` opens at depth 1 and takes the second pair, and each closer the pair
	// its opener took.
	qs := `q::before{content:open-quote}q::after{content:close-quote}`
	check("quotes: the pair at each depth, a closer matching its opener",
		gtext(qs, `<p><q id=a>a <q id=b>b</q></q></p>`,
			"a:before", "b:before", "b:after", "a:after"),
		"\"\u201c\" \"\u2018\" \"\u2019\" \"\u201d\"")
	check("quotes: the pairs `quotes` names",
		gtext(qs+`q{quotes:"<" ">" "{" "}"}`, `<p><q id=a>a <q id=b>b</q></q></p>`,
			"a:before", "b:before", "b:after", "a:after"), `"<" "{" "}" ">"`)
	// `none` DRAWS NOTHING AND STILL MOVES THE DEPTH, so the inner quote that
	// names marks again takes the second pair.
	check("quotes: none draws nothing and still moves the depth",
		gtext(qs+`#a{quotes:none}#b{quotes:auto}`, `<p><q id=a>a <q id=b>b</q></q></p>`,
			"a:before", "b:before"), "\"\" \"\u2018\"")
	check("quotes: no-open-quote moves the depth silently",
		gtext(`p::before{content:no-open-quote}`+qs, `<p id=p>a</p><q id=a>b</q>`,
			"p:before", "a:before"), "\"\" \"\u2018\"")
	check("quotes: a closer at depth 0 draws nothing, and the rest is still there",
		gtext(`p::before{content:close-quote "x"}`, `<p id=p>a</p>`, "p:before"),
		`"x"`)
	// AN `attr()` IS THE ORIGINATING ELEMENT'S ATTRIBUTE, and a string in the
	// run beside the others; a missing one is the empty string.
	check("attr: the element's attribute, in the run",
		gtext(`p::after{content:"[" attr(data-x) "]"}`, `<p id=p data-x=v>a</p>`,
			"p:after"), `"[v]"`)
	check("attr: and a missing one is the empty string",
		gtext(`p::after{content:"[" attr(data-x) "]"}`, `<p id=p>a</p>`,
			"p:after"), `"[]"`)
	check("attr: on the element's own content",
		gtext(`p{content:attr(title)}`, `<p id=p title=T>a</p>`, "p:self"),
		`"T"`)

	// --- AND AN IMAGE IN GENERATED CONTENT, which is the other arena the box
	// tree takes: `Display` (D777). What a BOX TREE can show about an image
	// node is its tag -- `div[img[]]` -- and not that it is REPLACED or that it
	// is an atomic inline, which is D737's finding and why two of its mutations
	// survived. Those two facts live in the display arena, so this asks the
	// arena.
	//
	// AND IT ASKS THE WHOLE CHAIN (D779), because a `content` list is more than
	// one node: the slot's cell names the FIRST and the rest follow by
	// `nf-next`, so a walk that stopped at the first would call
	// `content: "a" url(x) "b"` one box. Every node's row is printed, and a text
	// node's characters with it -- which is the one place the arena's DEFAULT
	// row is observable, since the box tree reads a text node as a text box and
	// never asks.
	slotRow := func(g *nomeapi.Engine, doc *nomeapi.Document,
		which int32) string {
		el := byID(doc, "d")
		pgen := doc.Generated(g)
		disp := doc.Display(g)
		base := el*boxtree.PgStride() + which*boxtree.PgSize()
		out := fmt.Sprintf("%d", port.CellsAt(pgen, base))
		for nd := port.CellsAt(pgen, base+2) - 1; nd >= 0; nd =
			dom.NodeAt(doc.Nodes, nd, dom.NfNext()) {
			if dom.NodeAt(doc.Nodes, nd, dom.NfKind()) == dom.NkElement() {
				out += fmt.Sprintf(" %s %d/%d rep=%d", doc.TagName(nd),
					port.CellsAt(disp, nd*display.DpSize()),
					port.CellsAt(disp, nd*display.DpSize()+1),
					port.CellsAt(disp, nd*display.DpSize()+display.DpReplaced()))
				continue
			}
			at := dom.NodeAt(doc.Nodes, nd, dom.NfStart())
			span := dom.NodeAt(doc.Nodes, nd, dom.NfSpan())
			txt := ""
			for i := at; i < at+span; i++ {
				txt += string(rune(port.CellsAt(doc.Text, i)))
			}
			out += fmt.Sprintf(" %d/%d rep=%d %q",
				port.CellsAt(disp, nd*display.DpSize()),
				port.CellsAt(disp, nd*display.DpSize()+1),
				port.CellsAt(disp, nd*display.DpSize()+display.DpReplaced()),
				txt)
		}
		return out
	}
	// THE DOCUMENT IS ONE ELEMENT AND THE SHEET IS THE CASE, and `found` says
	// which pictures this resolver has: `pic.png` and `two.png` resolve and
	// nothing else does, so a case can write a url that does not.
	slotImage := func(css, html string, which int32, found bool) string {
		cfgG := nomeapi.NewConfig()
		cfgG.BaseURL = "https://example.org/g/"
		cfgG.Resolver("https", func(u string) resources.Outcome {
			if found && u == "https://example.org/g/pic.png" {
				return resources.Outcome{Kind: resources.Found,
					Bytes: onePNG(7, 11)}
			}
			if u == "https://example.org/g/two.png" {
				return resources.Outcome{Kind: resources.Found,
					Bytes: onePNG(3, 4)}
			}
			return resources.Outcome{Kind: resources.Absent}
		})
		cfgG.Sheet(css, cascade.OrAuthor())
		g := nomeapi.New(cfgG)
		doc := g.Expand(html)
		doc.Resolve(g)
		return slotRow(g, doc, which)
	}
	oneDiv := `<html><body><div id=d>x</div></body></html>`
	oneItem := `<html><body><ul><li id=d>x</li></ul></body></html>`
	// THE ROWS THE ANSWERS ARE MADE OF, spelled once: a replaced image node is
	// an atomic inline (D738), and a generated TEXT node keeps the display
	// arena's default row -- which is `block flow` and is asserted here rather
	// than assumed, because a row that must be filled with SOMETHING is worth
	// saying out loud in one place.
	replacedRow := fmt.Sprintf("img %d/%d rep=%d", display.OtInline(),
		display.ItFlowRoot(), tags.UnReplaced())
	textRow := func(txt string) string {
		return fmt.Sprintf("%d/%d rep=%d %q", display.OtBlock(),
			display.ItFlow(), tags.UnNone(), txt)
	}
	check("an image in an element's own content is a replaced atomic inline",
		slotImage(`div { content: url(pic.png) }`, oneDiv,
			boxtree.PgSelf(), true),
		fmt.Sprintf("%d %s", boxtree.PgText(), replacedRow))
	// AND AN IMAGE THAT DID NOT RESOLVE IS NOT AN IMAGE ITEM AT ALL, which is
	// §3.3's rule read generally: `if the <image> represents a valid image …
	// otherwise, the element has no marker image`. What is left is the list's
	// other items, which here is nothing -- so there is NO NODE, and the box
	// that would have held it is empty rather than holding an empty text box.
	check("an image that did not resolve leaves nothing in the box",
		slotImage(`div { content: url(pic.png) }`, oneDiv,
			boxtree.PgSelf(), false),
		fmt.Sprintf("%d", boxtree.PgText()))
	check("and a string beside an unresolved image is still the box's text",
		slotImage(`div { content: "a" url(pic.png) }`, oneDiv,
			boxtree.PgSelf(), false),
		fmt.Sprintf("%d %s", boxtree.PgText(), textRow("a")))

	// --- AND A LIST OF MORE THAN ONE NODE (D779), which a `pgen` slot could
	// not hold: it names ONE node, so `content: "a" url(x) "b"` had no shape to
	// be and answered its strings as one box. The cell names the first of a
	// CHAIN now, and the three boxes are what a browser shows.
	check("a string, an image and a string are three nodes",
		slotImage(`div { content: "a" url(pic.png) "b" }`, oneDiv,
			boxtree.PgSelf(), true),
		fmt.Sprintf("%d %s %s %s", boxtree.PgText(), textRow("a"),
			replacedRow, textRow("b")))
	// AND AN ITEM THAT CONTRIBUTES NOTHING DOES NOT BREAK THE RUN EITHER: what
	// is left of `content: "a" url(gone.png) "b"` is the two strings, and they
	// are as adjacent as `"a" "b"` is -- so it is one node and not two.
	check("and an unresolved image between two strings breaks no run",
		slotImage(`div { content: "a" url(pic.png) "b" }`, oneDiv,
			boxtree.PgSelf(), false),
		fmt.Sprintf("%d %s", boxtree.PgText(), textRow("ab")))
	// AND CONSECUTIVE STRINGS ARE STILL ONE NODE, which is css-content-3's own
	// answer for `content: "a" "b"` -- one text run, and this is where the rule
	// that D774 stated as `two string items are one box's text` now lives: a
	// node per item would have made it two boxes.
	check("and two strings beside each other are one",
		slotImage(`div { content: "a" "b" }`, oneDiv,
			boxtree.PgSelf(), true),
		fmt.Sprintf("%d %s", boxtree.PgText(), textRow("ab")))
	// AND THE IMAGE INDEX IS THE RESOLVE PHASE'S. The store is keyed by WHICH
	// image the value names, so the second `url()` is the second key -- and a
	// walk that asked for the first every time would answer the FIRST picture
	// for both. Here the second url resolves and the first does not, so an
	// index that did not move answers nothing at all.
	check("the second image of a list is the second key",
		slotImage(`div { content: url(gone.png) url(two.png) }`, oneDiv,
			boxtree.PgSelf(), true),
		fmt.Sprintf("%d %s", boxtree.PgText(), replacedRow))
	// D1160: a gradient is an <image> and now consumes its own resource key.
	// The mock resolves both images; the string proves their source order.
	check("a gradient item has its own image place",
		slotImage(`div { content: linear-gradient(red, blue) "a" url(pic.png) }`,
			oneDiv, boxtree.PgSelf(), true),
		fmt.Sprintf("%d %s %s %s", boxtree.PgText(), replacedRow, textRow("a"), replacedRow))

	// --- AND `contents` ON A PSEUDO-ELEMENT (D780), which css-content-3 §2's
	// own example writes: `foo { content: none } foo::after { content:
	// contents }` puts the element's descendants inside the `::after` box. The
	// arena says it with -1 in the node cell, which no node and no empty arena
	// can be.
	//
	// ONCE PER ELEMENT, checked in the order element, `::before`, `::after`, so
	// what this asks is WHICH slot ended up with the -1 -- and a pseudo-element
	// that may not have them treats the item as an item this build cannot
	// resolve: it contributes nothing and stops nothing.
	claim := func(css string) string {
		cfgG := nomeapi.NewConfig().Sheet(css, cascade.OrAuthor())
		g := nomeapi.New(cfgG)
		doc := g.Expand(`<html><body><div id=d>x</div></body></html>`)
		el := byID(doc, "d")
		pgen := doc.Generated(g)
		out := ""
		for _, w := range []int32{boxtree.PgBefore(), boxtree.PgAfter(),
			boxtree.PgSelf()} {
			base := el*boxtree.PgStride() + w*boxtree.PgSize()
			if out != "" {
				out += " "
			}
			// AND A POSITIVE CELL IS PRINTED AS `n`, because WHICH node it is
			// is not the question here -- the three readings are: nothing, a
			// node, and the element's descendants.
			node := fmt.Sprintf("%d", port.CellsAt(pgen, base+2))
			if port.CellsAt(pgen, base+2) > 0 {
				node = "n"
			}
			out += fmt.Sprintf("%d/%s", port.CellsAt(pgen, base), node)
		}
		return out
	}
	// THE ELEMENT KEEPS THEM BY DEFAULT, which is what `normal` computes to on
	// an element -- so a `::after` asking for them is refused and its box holds
	// what is left of its list, which here is nothing.
	noBox := fmt.Sprintf("%d/0", display.OtNone())
	check("the element keeps its descendants unless it says otherwise",
		claim(`div::after { content: contents }`),
		fmt.Sprintf("%s %d/0 %d/0", noBox, display.OtInline(),
			boxtree.PgKeeps()))
	// AND SO DOES AN ELEMENT THAT SAYS `contents` OUT LOUD, which is the same
	// answer arrived at differently: `normal` computes to `contents` on an
	// element, so a document that writes it is saying the default -- and the
	// pseudo-element is refused for the same reason.
	check("and an element that says `contents` keeps them too",
		claim(`div { content: contents } div::before { content: contents }`),
		fmt.Sprintf("%d/0 %s %d/0", display.OtInline(), noBox,
			boxtree.PgKeeps()))
	// AND `content: none` ON THE ELEMENT FREES THEM, which is the section's own
	// example: the `::after` box holds the children.
	check("and `content: none` on the element frees them for a pseudo-element",
		claim(`div { content: none } div::after { content: contents }`),
		fmt.Sprintf("%s %d/-1 %d/0", noBox, display.OtInline(),
			boxtree.PgEmpty()))
	// AND THE `::before` IS ASKED FIRST, which is the order the section gives:
	// with both asking, the `::before` has them and the `::after` does not.
	check("and the ::before is asked before the ::after",
		claim(`div { content: none } div::before { content: contents }`+
			`div::after { content: contents }`),
		fmt.Sprintf("%d/-1 %d/0 %d/0", display.OtInline(),
			display.OtInline(), boxtree.PgEmpty()))
	// AND AN ELEMENT WHOSE OWN CONTENT IS TEXT HAS NOT KEPT THEM EITHER: it
	// used `content` for something else, so `contents` is still free -- which
	// is what `checked depth-first in the order element, ::before, ::after`
	// means when the element's answer is neither `contents` nor `none`.
	check("and an element whose content is text has not kept them",
		claim(`div { content: "z" } div::before { content: contents }`),
		fmt.Sprintf("%d/-1 %s %d/n", display.OtInline(), noBox,
			boxtree.PgText()))
	// AND THE DESCENDANTS WIN OVER THE REST OF THE LIST, which is D736's answer
	// to the open question the section marks `Issue`, now made for a
	// pseudo-element too: a box holding a subtree AND characters has no order
	// css-content-3 states, and the subtree is the bigger thing.
	check("and `contents` beside a string is still the descendants",
		claim(`div { content: none } div::before { content: "a" contents }`),
		fmt.Sprintf("%d/-1 %s %d/0", display.OtInline(), noBox,
			boxtree.PgEmpty()))

	// --- AND A PSEUDO-ELEMENT'S IMAGE, which is the fourth dimension the image
	// store grew (D778). `resolveCSSImages` walked the ELEMENT arena and
	// nothing else, so `div::before { content: url(pic.png) }` was never
	// fetched -- and an image that did not resolve is not an image item at all
	// (§3.3), which is how a declaration that names a picture answered nothing.
	check("a ::before's content can be an image",
		slotImage(`div::before { content: url(pic.png) }`, oneDiv,
			boxtree.PgBefore(), true),
		fmt.Sprintf("%d %s", display.OtInline(), replacedRow))
	check("and an unresolved one leaves the box empty, as an element's does",
		slotImage(`div::before { content: url(pic.png) }`, oneDiv,
			boxtree.PgBefore(), false),
		fmt.Sprintf("%d", display.OtInline()))
	// AND THE STORE IS KEYED BY THE PSEUDO-ELEMENT AND NOT ONLY BY THE
	// PROPERTY, which is what the fourth dimension is for: `content` on the
	// ::before and `content` on the ::after are the same element and the same
	// property, so a store that keyed only (element, property, index) would
	// hand the ::after whatever the ::before fetched -- and here the ::after's
	// own url does not resolve, so the answer it would be handed is a picture
	// no declaration of its own named.
	check("one pseudo-element's image is not another's",
		slotImage(`div::before { content: url(pic.png) }`+
			`div::after { content: url(gone.png) }`, oneDiv,
			boxtree.PgAfter(), true),
		fmt.Sprintf("%d", display.OtInline()))
	// AND THE FALLBACK TO THE ELEMENT'S KEY IS `Inherits`' AND NOT EVERY
	// PROPERTY'S. A pseudo-element inherits from its originating element
	// (D776), and `content` is not an inherited property -- so an element's own
	// `content: url()` is not its ::after's, and the ::after has no image.
	check("and an element's own content image is not its ::after's",
		slotImage(`div { content: url(pic.png) }`+
			`div::after { content: url(gone.png) }`, oneDiv,
			boxtree.PgAfter(), true),
		fmt.Sprintf("%d", display.OtInline()))
	// --- AND WHICH SHEET THE DECLARATION WAS WRITTEN IN is what a reference in
	// a pseudo-element's value resolves against (css-values §4.2), the same as
	// one in an element's -- so `pseudoOwn` answers the WINNING ROW's sheet and
	// not the document's base. A linked sheet one directory down is where the
	// two are different answers, and an image fetched against the wrong one is
	// an image that did not resolve, which is no image item at all (§3.3).
	//
	// AND IT IS ALSO WHERE THE PSEUDO-ELEMENT'S ARENA IS BUILT AFTER THE
	// SECOND CASCADE: the sheet that declares the `::before` arrives during the
	// resolve phase, so a `content` read from an arena built before it would
	// find nothing at all.
	linkedPseudo := func() string {
		cfgG := nomeapi.NewConfig()
		cfgG.BaseURL = "https://example.org/g/"
		cfgG.Resolver("https", func(u string) resources.Outcome {
			switch u {
			case "https://example.org/g/css/s.css":
				return resources.Outcome{Kind: resources.Found,
					Bytes: []byte(`div::before { content: url(pic.png) }`)}
			case "https://example.org/g/css/pic.png":
				return resources.Outcome{Kind: resources.Found,
					Bytes: onePNG(7, 11)}
			}
			return resources.Outcome{Kind: resources.Absent}
		})
		g := nomeapi.New(cfgG)
		doc := g.Expand(`<html><head>` +
			`<link rel=stylesheet href=css/s.css></head>` +
			`<body><div id=d>x</div></body></html>`)
		doc.Resolve(g)
		return slotRow(g, doc, boxtree.PgBefore())
	}
	check("a ::before's image resolves against the sheet it was written in",
		linkedPseudo(), fmt.Sprintf("%d %s", display.OtInline(), replacedRow))
	// AND A PSEUDO-ELEMENT'S ARENA DOES NOT OUTLIVE THE CASCADE THAT MADE IT.
	// The resolve phase runs the cascade AGAIN when a `<link>` brought sheets,
	// and an arena built before that is an answer from a document that no
	// longer exists -- which is the kind of staleness nothing would notice,
	// because the answer it gives is the one the page had a moment ago.
	staleAsk := func() string {
		cfgG := nomeapi.NewConfig()
		cfgG.BaseURL = "https://example.org/g/"
		cfgG.Resolver("https", func(u string) resources.Outcome {
			if u == "https://example.org/g/s.css" {
				return resources.Outcome{Kind: resources.Found,
					Bytes: []byte(`div::before { content: "x" }`)}
			}
			return resources.Outcome{Kind: resources.Absent}
		})
		g := nomeapi.New(cfgG)
		doc := g.Expand(`<html><head>` +
			`<link rel=stylesheet href=s.css></head>` +
			`<body><div id=d>t</div></body></html>`)
		el := byID(doc, "d")
		was := doc.PseudoWinner(g, el, "before", "content")
		doc.Resolve(g)
		return fmt.Sprintf("%q then %q", was,
			doc.PseudoWinner(g, el, "before", "content"))
	}
	check("and it is asked again when the resolve phase brings a sheet",
		staleAsk(), `"" then "\"x\""`)

	// A PSEUDO-ELEMENT THIS BUILD DOES NOT HAVE ANSWERS NOTHING, and this row
	// used to be a case in `test/cascade/cascade.json` -- where it could not be
	// asked. That corpus hands `cc-collect-as` a pseudo CODE, and there is no
	// code for `::placeholder`: `kin/selectors.kin` refuses it on purpose,
	// because "a pseudo-element that parses and generates nothing would be a
	// selector that silently keeps declarations nobody applies". So the harness
	// had to either invent a number or treat the name as a typo, and it chose
	// typo and exited -- `bb cascade` had been failing outright.
	//
	// THE CLAIM IS THE HOST'S, which is why it belongs here: `pseudoCode` maps a
	// name it does not know to -1, and -1 already means THE ELEMENT ITSELF, so
	// the guard that answers "" rather than the element's own value is the whole
	// of the behaviour. Without it `::placeholder` would quietly answer about the
	// `p`, which is a wrong answer dressed as a right one.
	cfgNP := nomeapi.NewConfig()
	engNP := nomeapi.New(cfgNP)
	dNP := engNP.Expand(
		`<html><body><p id=t style="content: 'e'">t</p></body></html>`)
	elNP := byID(dNP, "t")
	check("a pseudo-element this build does not have answers nothing",
		dNP.PseudoValue(engNP, elNP, "placeholder", "content"), "")
	// AND A NAME THAT IS NOT A PSEUDO-ELEMENT AT ALL answers the same, which is
	// the row that says the guard is about the CODE and not about a list of
	// spellings somebody has to keep.
	check("and so does a name that is not a pseudo-element at all",
		dNP.PseudoValue(engNP, elNP, "zznotathing", "content"), "")
	// AND `::before` STILL ANSWERS, so the two rows above are not passing
	// because the whole call answers nothing.
	engNQ := nomeapi.New(nomeapi.NewConfig())
	dNQ := engNQ.Expand(
		`<html><head><style>p::before{content:"x"}</style></head>` +
			`<body><p id=t>t</p></body></html>`)
	// WHERE A LIST ITEM'S MARKER SITS -- css-lists-3 3.5, and the reason these
	// rows exist is that NOTHING READ THE PROPERTY AT ALL until now. HTML's
	// quirks-mode sheet has said `li { list-style-position: inside }` since D519
	// and `nome.boxtree` made an outside marker regardless, because a comment
	// there said the declaration was unreachable. It was reachable.
	//
	// AND THE QUIRKS BLOCK IS THREE RULES AND NOT ONE, which is why a plain
	// `<ul><li>` is NOT the case that shows it: `li` is `inside`, a list inside
	// an `li` is back to `outside`, and a list ITEM inside a list is `unset` --
	// so the quirk only bites an `li` that is not in a list, which is what it is
	// for.
	lsp := func(doctype, html, id string) string {
		e := nomeapi.New(nomeapi.NewConfig())
		doc := e.Expand(doctype + html)
		return doc.Value(byID(doc, id), "list-style-position")
	}
	check("a quirks-mode li outside a list is inside",
		lsp("", `<html><body><div><li id=t>a</li></div></body></html>`, "t"),
		"inside")
	check("and in standards mode it is not",
		lsp("<!DOCTYPE html>",
			`<html><body><div><li id=t>a</li></div></body></html>`, "t"),
		"outside")
	check("and a quirks-mode li INSIDE a list is not either",
		lsp("", `<html><body><ul><li id=t>a</li></ul></body></html>`, "t"),
		"outside")

	check("and a pseudo-element it does have still answers",
		dNQ.PseudoValue(engNQ, byID(dNQ, "t"), "before", "content"), `"x"`)
	// --- AND §3.2'S SECOND CONDITION, the marker image: `list-style-image`
	// naming a valid image is a marker box holding an anonymous inline replaced
	// element AND a text run of a single space, in that order -- which is a
	// chain of two nodes like any other list (D779).
	check("a list item's marker image is a replaced box and a space",
		slotImage(`li { list-style-image: url(pic.png) }`, oneItem,
			boxtree.PgMarker(), true),
		fmt.Sprintf("%d %s %s", marker.MkImage()+1, replacedRow, textRow(" ")))
	// AND AN IMAGE THAT DID NOT RESOLVE IS `none`, which §3.3 says in so many
	// words -- so the fill falls through to the third condition, the counter
	// style, which since D862 this layer DOES answer: a `disc` marker string.
	// Until then the cell stayed `mk-unsaid` and the marker box stayed empty.
	check("and one that did not resolve falls through to the marker string",
		slotImage(`li { list-style-image: url(pic.png) }`, oneItem,
			boxtree.PgMarker(), false),
		fmt.Sprintf("%d %s", marker.MkString()+1, textRow("\u2022 ")))
	// AND THE ::marker'S OWN `content` WINS, which is §3.2's order: `the first
	// of these conditions that is true`, and the content list is the first.
	check("a ::marker's own content beats the image",
		slotImage(`li { list-style-image: url(pic.png) }`+
			`li::marker { content: "z" }`, oneItem,
			boxtree.PgMarker(), true),
		fmt.Sprintf("%d %s", marker.MkContent()+1, textRow("z")))
	// AND `content: none` IS STILL CONDITION ONE. It is `not normal`, so the
	// image must NOT be reached -- a marker box with no contents is a different
	// answer from a marker box with a picture in it, and P3.19's leaf is where
	// the empty one is settled.
	check("and `content: none` on a ::marker does not fall to the image",
		slotImage(`li { list-style-image: url(pic.png) }`+
			`li::marker { content: none }`, oneItem,
			boxtree.PgMarker(), true), "0")

	// --- P3.13 S1: a float is laid out AS A BOX, in flow and shrink-to-fit
	// (D976). `af-flow` stays 1 until a later slice, so a float still takes
	// flow space -- what changes is its OWN box: `rd-shrink-inline-blocks`
	// gives an `auto`-width float the same shrink-to-fit an inline-block
	// gets, and `bl-inline-offset` puts an END float at `avail` less its
	// margin box rather than at `margin-start`. `text-align: right` on the
	// child paragraph makes the float's own width visible: a shrink-to-fit
	// float is exactly as wide as `ab`, so the text sits flush at the
	// float's own left edge either way.
	{
		firstX := func(body string) float64 {
			m := regexp.MustCompile(`1 0 0 1 ([0-9.]+) [0-9.]+ Tm`).FindSubmatch(dtDoc(body))
			if m == nil {
				return -1
			}
			v, _ := strconv.ParseFloat(string(m[1]), 64)
			return v
		}
		at := func(style string) string {
			return `<div style="` + style + `"><p style="width:auto;text-align:right">ab</p></div>`
		}
		// A SHRINK-TO-FIT START FLOAT sits at the near edge, as every box
		// without an `auto` margin always has: `bl-inline-offset` needed no
		// change for this half.
		check("a start float is shrink-to-fit, at the near edge",
			fmt.Sprint(firstX(at("float:left"))), "0")
		// AND AN END FLOAT SITS AT THE FAR EDGE (`avail` less its own
		// shrink-to-fit width, 478.125 - 14.015625pt of `ab`) -- the one
		// case `bl-inline-offset` had no rule for before this slice.
		check("and an end float sits at the far edge",
			fmt.Sprint(firstX(at("float:right"))), "464.109375")
		// AND AN EXPLICIT WIDTH IS NOT SHRUNK: a 100px (75pt) float still
		// places its child paragraph's text against ITS OWN edge, flush
		// right in a box wider than `ab` -- 75 - 14.015625.
		check("and a float with an explicit width is not shrink-to-fit",
			fmt.Sprint(firstX(at("float:left;width:100px"))), "60.984375")
	}

	// --- P3.13 S4: FLOATS LEAVE THE FLOW AND TEXT WRAPS BESIDE THEM (D880).
	// The hosts set `af-flow` 0 for a block-level float, which turns on
	// S2's placement and S3's bands; `Project` breaks each paragraph against
	// the previous round's bands and re-runs a round when they changed.
	// Every float here is 100px (75pt) wide and every paragraph's lines
	// 20px (15pt) tall; 607.08984375 is a first baseline at the page top.
	{
		tms := func(body string) [][2]float64 {
			var out [][2]float64
			for _, m := range regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`).FindAllSubmatch(dtDoc(body), -1) {
				x, _ := strconv.ParseFloat(string(m[1]), 64)
				y, _ := strconv.ParseFloat(string(m[2]), 64)
				out = append(out, [2]float64{x, y})
			}
			return out
		}
		first := func(body string) string {
			t := tms(body)
			if len(t) == 0 {
				return "none"
			}
			return fmt.Sprint(t[0][0], " ", t[0][1])
		}
		fl := `<div style="float:left;width:100px;height:50px"></div>`
		fr := `<div style="float:right;width:100px;height:50px"></div>`
		// A START FLOAT TAKES NO FLOW SPACE, so the paragraph after it starts
		// at the top -- and its line starts past the float's right edge.
		check("a paragraph beside a start float starts at the top, past it",
			first(fl+`<p>ab</p>`), "75 607.08984375")
		// AN END FLOAT LEAVES A START-ALIGNED LINE WHERE IT WAS, and a
		// right-aligned one ends at the float: 478.125 - 75 - 14.015625.
		check("and beside an end float a start-aligned line does not move",
			first(fr+`<p style="width:auto">ab</p>`), "0 607.08984375")
		check("and a right-aligned line ends at the end float",
			first(fr+`<p style="width:auto;text-align:right">ab</p>`),
			"389.109375 607.08984375")
		// A LINE BELOW THE FLOAT HAS THE WHOLE COLUMN AGAIN: a 30px float
		// is beside the first two 20px lines and not the third.
		long := strings.Repeat("ab cd ef gh ", 30)
		{
			// A `Tm` PER RUN and not per line, so each line is the smallest
			// x among the runs on one baseline, in order.
			var xs []float64
			var ys []float64
			for _, p := range tms(`<div style="float:left;width:100px;height:30px"></div><p>` + long + `</p>`) {
				if len(ys) == 0 || ys[len(ys)-1] != p[1] {
					ys, xs = append(ys, p[1]), append(xs, p[0])
				} else if p[0] < xs[len(xs)-1] {
					xs[len(xs)-1] = p[0]
				}
			}
			got := "none"
			if len(xs) > 2 {
				got = fmt.Sprint(xs[0], " ", xs[1], " ", xs[2], " ", xs[len(xs)-1])
			}
			check("and a long paragraph's lines below the float start at the edge",
				got, "75 75 0 0")
		}
		// `clear` MOVES THE PARAGRAPH BELOW THE FLOAT: 37.5pt lower.
		check("and clear: left moves the paragraph below the float",
			first(fl+`<p style="clear:left">ab</p>`), "0 569.58984375")
		// A BAND TOO NARROW FOR THE LINE moves it down past the float: the
		// float leaves 5px (3.75pt) of a 400px paragraph, and `ab` is 14pt.
		check("and a line too wide for the band goes below the float",
			first(`<div style="float:left;width:395px;height:50px"></div><p>ab</p>`),
			"0 569.58984375")
		// AND THE DROP IS PART OF THE LINE'S HEIGHT, so the paragraph after
		// it starts one line below the dropped line and not inside it.
		{
			t := tms(`<div style="float:left;width:395px;height:50px"></div><p>ab</p><p>cd</p>`)
			got := "none"
			if len(t) > 0 {
				// THE LAST LINE'S FIRST RUN: a `Tm` per run, not per line.
				k := len(t) - 1
				for k > 0 && t[k-1][1] == t[k][1] {
					k--
				}
				got = fmt.Sprint(t[k][0], " ", t[k][1])
			}
			check("and the paragraph after a dropped line starts below it",
				got, "0 554.58984375")
		}
		// TWO START FLOATS SIT SIDE BY SIDE, the second past the first.
		check("and a second start float sits beside the first",
			first(fl+`<div style="float:left;width:100px"><p style="width:auto">b</p></div>`),
			"75 607.08984375")
		// AND THE LOOP SETTLES: round 0 breaks with no bands, round 1 with
		// the bands round 0 found, and round 2 sees nothing move.
		{
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			g := nomeapi.New(cfg)
			d := g.Expand(`<html><head><style>` + fontCSS +
				`body{margin:0;display:contents}p{font:16px A;line-height:20px;width:400px;margin:0}` +
				`</style></head><body>` + fl + `<p>` + long + `</p></body></html>`)
			d.Resolve(g)
			pr := g.Project(d, nomeapi.Medium{
				Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
				Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
			})
			check("and a document with a float settles in at most three rounds",
				fmt.Sprint(pr.Settled(), pr.Rounds() <= 3), "true true")
		}
		// AND A DOCUMENT THAT CYCLES IS DRAWN FROM ITS WINNER'S ROUND (D1067).
		// A paragraph whose float band depends on its own page break: banded
		// over four lines it takes five and splits 3|2, so the band is clipped
		// to three; banded over three it takes four and fits, so the band is
		// the whole float again. The loop stops on the repeat with the LAST
		// round's arenas in hand, and `rd-absolute` read the WINNER's state --
		// so the absolute box was drawn on the winner's page (0) at the
		// offset its containing block had on the other round's page (1), and
		// `PageOf` named a page the block was not drawn on. Now the loop runs
		// on to the winner's round: both on page 0, the block at 815px
		// (52160) under the 735px fill and four 20px lines.
		{
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			g := nomeapi.New(cfg)
			d := g.Expand(`<html><head><style>` + fontCSS +
				`body{margin:0;display:contents}p{font:16px A;line-height:20px;width:400px;margin:0}` +
				`#fill{height:735px}#f{float:left;width:100px;height:65px}` +
				`#after{height:5px;position:relative;background-color:#ff0000}` +
				`#abs{position:absolute;top:0;left:0;width:10px;height:10px;background-color:#00ff00}` +
				`</style></head><body><div id=fill></div><div id=f></div><p>` +
				strings.Repeat("ab cd ef gh ij kl mn op qr st uv wx yz ", 4) + `ab cd</p>` +
				`<div id=after><div id=abs></div></div><p>tail</p></body></html>`)
			d.Resolve(g)
			pr := g.Project(d, nomeapi.Medium{
				Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
				Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
			})
			// EACH FILL'S PAGE AND TOP, told apart by width: the block is the
			// page's width, the absolute box 10px.
			where := map[int32]string{}
			for page := int32(0); page < pr.Pages(); page++ {
				tape := port.NewCells()
				pr.DisplayList(g, d, page, tape)
				for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
					pa := displaylist.DlFillPathAt(tape, at)
					if port.CellsAt(tape, pa) != 1 {
						continue
					}
					w := port.CellsAt(tape, pa+4) - port.CellsAt(tape, pa+2)
					where[w] = fmt.Sprint(page, " ", port.CellsAt(tape, pa+3))
				}
			}
			afterBox := int32(-1)
			for b := int32(0); b < d.BoxCount(g); b++ {
				if d.BoxAt(g, b, boxtree.BfEl()) == byID(d, "after") {
					afterBox = b
				}
			}
			// AND SINCE D1069 IT DOES NOT CYCLE AT ALL: the bands repeat a
			// round further back than the last, so the paragraph is PINNED to
			// the union of the two -- the float's whole height, five lines,
			// split 3|2 -- and the loop settles. The block and its absolute
			// child follow the paragraph's last two lines onto page 1, at
			// 40px (2560), both drawn there and `PageOf` saying so. (D1067's
			// expectation was the winner's round, page 0 at 52160.)
			check("a cycling document draws a positioned box where its block is drawn",
				where[40800]+" "+where[640], "1 2560 1 2560")
			check("and PageOf names the page the block is drawn on",
				fmt.Sprint(pr.PageOf(afterBox)), "1")
			// AND THE UNION IS WHAT ITS TEXT WAS BROKEN AGAINST: the fourth
			// line -- page 1's first -- still starts past the float (100px,
			// 6400) though the float stayed on page 0, and the fifth and the
			// next paragraph start at nought.
			{
				tape := port.NewCells()
				pr.DisplayList(g, d, 1, tape)
				var xs []string
				for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
					pa := displaylist.DlFillPathAt(tape, at)
					if port.CellsAt(tape, pa) != 1 {
						xs = append(xs, fmt.Sprint(port.CellsAt(tape, pa+2)))
					}
				}
				check("and the pinned paragraph's text avoids every band of the cycle",
					strings.Join(xs, " "), "6400 0 0")
			}
			check("and the pinned loop settles: three rounds, a pinned fourth, a free fifth",
				fmt.Sprint(pr.Settled(), " ", pr.Rounds()), "true 5")
		}

		// AND AN ATOMIC INLINE (D927) BESIDE A FLOAT SITS IN THE LINE'S OWN
		// BAND, exactly where the text around it does -- `pa-place-atomics`
		// read the paragraph's plain `avail` and no drop until this fixed it.
		// The atomic is a 20px by 10px (15pt by 7.5pt) inline-block with no
		// margin or border, so its background is its border box.
		rectOf := func(body string) (float64, float64, float64, bool) {
			m := regexp.MustCompile(`([0-9.]+) ([0-9.]+) m\n([0-9.]+) [0-9.]+ l`).
				FindSubmatch(dtDoc(body))
			if m == nil {
				return 0, 0, 0, false
			}
			x0, _ := strconv.ParseFloat(string(m[1]), 64)
			y0, _ := strconv.ParseFloat(string(m[2]), 64)
			x1, _ := strconv.ParseFloat(string(m[3]), 64)
			return x0, y0, x1, true
		}
		lastX := func(body string) float64 {
			t := tms(body)
			if n := len(t); n > 0 {
				return t[n-1][0]
			}
			return -1
		}
		ib := `<span style="display:inline-block;width:20px;height:10px;` +
			`background-color:#00ff00"></span>`
		// A START FLOAT: the text run after the atomic (`b`) starts exactly
		// its 15pt border box past the atomic's own left edge, and the
		// atomic sits no sooner than the float's own band start, 75 -- the
		// same offset D980 gives the text beside this float. 614.58984375 is
		// the atomic's own top edge above its baseline, unrelated to the
		// float: an empty inline-block's baseline is its bottom margin edge
		// (CSS 2.1 10.8.1), so its 7.5pt fill ends on its line's
		// 607.08984375, which this line is too (its band is wide enough that
		// it never drops). D1220: it was 617.953125, 10.86328125 above, while
		// an empty inline-block took the line's metrics instead of its height.
		{
			body := fl + `<p>a` + ib + `b</p>`
			x0, y0, _, ok := rectOf(body)
			bx := lastX(body)
			got := "no fill"
			if ok {
				got = fmt.Sprint(x0 >= 75, bx-x0, " ", y0)
			}
			check("an atomic inline beside a start float sits in its band",
				got, "true 15 614.58984375")
		}
		// AND AN END FLOAT, RIGHT-ALIGNED: the same band `ab` is measured
		// against (403.125 = 478.125 - 75), so the content -- `a`, the
		// atomic, `b` -- ends flush at its far edge and not the column's.
		{
			body := fr + `<p style="width:auto;text-align:right">a` + ib + `b</p>`
			x0, y0, x1, ok := rectOf(body)
			bx := lastX(body)
			got := "no fill"
			if ok {
				got = fmt.Sprint(bx-x0, " ", y0, " ", x1 <= 403.125+0.001)
			}
			check("and one beside an end float, right-aligned, ends at its band",
				got, "15 614.58984375 true")
		}
		// AND A LINE TOO NARROW FOR THE BAND, with the atomic on it, drops
		// below the float exactly as a plain line of text does (D980's own
		// "0 569.58984375" for `<p>ab</p>`): once it is below the float the
		// band is the whole column again, so `a` sits at the paragraph's own
		// edge and not past where the float would have shifted it, and the
		// atomic keeps the SAME 7.5pt of its own above `a`'s baseline
		// that an undropped line gives it -- the drop carried into `cum`
		// and not lost.
		{
			body := `<div style="float:left;width:395px;height:50px"></div>` +
				`<p>a` + ib + `b</p>`
			x0, y0, _, ok := rectOf(body)
			ax := first(body)
			got := "no fill"
			if ok {
				got = fmt.Sprint(x0 >= 0 && x0 < 75, y0, " ", ax)
			}
			check("and an atomic on a line dropped below a float sits at the edge",
				got, "true 577.08984375 0 569.58984375")
		}

		// --- D982: A FLOAT COUNTS TOWARD ITS CONTAINER'S INTRINSIC SIZES.
		// `kin/intrinsic.kin` no longer skips a float in `in-inner`/`in-fill`:
		// min-content takes the largest of every counted child's outer size,
		// floats included, and max-content sums CONSECUTIVE floats into a run
		// that resets at a `clear` and at an in-flow block. The container
		// here is itself a shrink-to-fit float (D976), so its rendered width
		// is exactly its max-content size -- visible as where its background
		// rect starts.
		//
		// TWO 100px (75pt) FLOATS SIDE BY SIDE SUM: the container is 150pt
		// wide, not the nought it was before this fix. x0 is 478.125 - 150.
		{
			x0, _, _, ok := rectOf(`<div style="float:right;background-color:#00ff00">` +
				`<div style="float:left;width:100px;height:10px"></div>` +
				`<div style="float:left;width:100px;height:10px"></div></div>`)
			got := "no fill"
			if ok {
				got = fmt.Sprint(x0)
			}
			check("a float's run gives its container a non-zero intrinsic width",
				got, "328.125")
		}
		// AND `clear` ENDS A RUN BEFORE IT SUMS WITH THE NEXT FLOAT: a 100px
		// (75pt) float then a 150px (112.5pt) one with `clear:left` on the
		// second sit in two separate runs, so the container is 112.5pt wide
		// -- the wider of the two taken apart -- and not 187.5pt, their sum.
		// x0 is 478.125 - 112.5.
		{
			x0, _, _, ok := rectOf(`<div style="float:right;background-color:#00ff00">` +
				`<div style="float:left;width:100px;height:10px"></div>` +
				`<div style="float:left;width:150px;height:10px;clear:left">` +
				`</div></div>`)
			got := "no fill"
			if ok {
				got = fmt.Sprint(x0)
			}
			check("and clear resets the run instead of letting it sum across",
				got, "365.625")
		}
		// AND A FLOAT WIDER THAN THE IN-FLOW BLOCK AFTER IT WINS, which is
		// `max(run, its own outer max)` and not the run plus it: a 300px
		// (225pt) float beside a 50px (37.5pt) block gives a 225pt
		// container, past the block's own width and short of their sum
		// (262.5pt). x0 is 478.125 - 225.
		{
			x0, _, _, ok := rectOf(`<div style="float:right;background-color:#00ff00">` +
				`<div style="float:left;width:300px;height:10px"></div>` +
				`<div style="width:50px;height:10px"></div></div>`)
			got := "no fill"
			if ok {
				got = fmt.Sprint(x0)
			}
			check("and a float wider than the block after it sets the width",
				got, "253.125")
		}

		// --- P3.13 INLINE FLOATS S3: A FLOAT INSIDE INLINE CONTENT. The box
		// tree keeps it outer-inline (inner `flow-root`), its placeholder
		// takes no advance and marks its ANCHOR, `TextPass` writes the line
		// and the advance before it each pass, and the paragraph's own
		// `bl-inline-floats` places it: on its anchor's line if it fits
		// beside what precedes it there, else at the next line's top. The
		// paragraph is banded by it next round (S2), so the text it
		// precedes on its line wraps round it too. `ifl`/`ifr` are 100px
		// (75pt) by 50px spans.
		ifl := `<span style="float:left;width:100px;height:50px"></span>`
		ifr := `<span style="float:right;width:100px;height:50px"></span>`
		check("an inline float at a paragraph's start pushes its line past it",
			first(`<p>`+ifl+`ab</p>`), "75 607.08984375")
		// AND ONE AFTER `ab ` FITS ON ITS LINE, so the WHOLE line moves past
		// it, the text before the anchor included -- as a browser draws it.
		check("and one mid-line that fits moves the whole line past it",
			first(`<p>ab `+ifl+`cd</p>`), "75 607.08984375")
		// AN END FLOAT, right-aligned: `ab` ends at the float, 478.125 - 75
		// - 14.015625, exactly as beside a block-level end float (D980).
		check("and a right-aligned line ends at an inline end float",
			first(`<p style="width:auto;text-align:right">ab`+ifr+`</p>`),
			"389.109375 607.08984375")
		// ANCHORED ON THE THIRD LINE, after two `<br>`s: a 30px (22.5pt)
		// float at that line's top bands the third and fourth 15pt lines
		// and not the fifth.
		{
			var xs []float64
			var ys []float64
			for _, p := range tms(`<p>ab<br>cd<br><span style="float:left;width:100px;height:30px"></span>` +
				long + `</p>`) {
				if len(ys) == 0 || ys[len(ys)-1] != p[1] {
					ys, xs = append(ys, p[1]), append(xs, p[0])
				} else if p[0] < xs[len(xs)-1] {
					xs[len(xs)-1] = p[0]
				}
			}
			got := "none"
			if len(xs) > 4 {
				got = fmt.Sprint(xs[0], " ", xs[1], " ", xs[2], " ", xs[3], " ", xs[4])
			}
			check("and a float anchored on a later line bands from that line",
				got, "0 0 75 75 0")
		}
		// A FLOAT TOO WIDE FOR WHAT PRECEDES IT goes to the NEXT line's top:
		// 395px (296.25pt) after `ab ` does not fit the 300pt line, so the
		// float's top is one 15pt line lower than the same float anchored
		// at the start -- and the first line is not banded at all.
		{
			wide := `<span style="float:left;width:395px;height:50px;background-color:#00ff00"></span>`
			_, yStart, _, ok1 := rectOf(`<p>` + wide + `ab</p>`)
			_, yAfter, _, ok2 := rectOf(`<p>ab ` + wide + `cd</p>`)
			got := "no fill"
			if ok1 && ok2 {
				got = fmt.Sprint(yStart-yAfter, " ", first(`<p>ab `+wide+`cd</p>`), " ",
					first(`<p>`+wide+`ab</p>`))
			}
			check("and one that does not fit beside its line drops to the next",
				got, "15 0 607.08984375 0 569.58984375")
		}
		// A FLOW-ROOT PARAGRAPH IS BANDED BY ITS OWN FLOAT (S2) ...
		check("and a flow-root paragraph wraps its own inline float",
			first(`<p style="overflow:hidden">`+ifl+`ab</p>`), "75 607.08984375")
		// ... AND CONTAINS IT (§10.6.7), though the text pass wrote its
		// height into the model: `cd` starts below the 50px (37.5pt) float
		// and not one 15pt line down. The float is the flow root's own, so
		// `cd` is not banded by it either way.
		{
			t := tms(`<p style="overflow:hidden">` + ifl + `ab</p><p>cd</p>`)
			got := "none"
			if len(t) > 0 {
				// THE LAST LINE'S FIRST RUN: a `Tm` per run, not per line.
				k := len(t) - 1
				for k > 0 && t[k-1][1] == t[k][1] {
					k--
				}
				got = fmt.Sprint(t[k][0], " ", t[k][1])
			}
			check("and a flow-root paragraph's height contains its inline float",
				got, "0 569.58984375")
		}
		// AND A SHRINK-TO-FIT CONTAINER COUNTS THE FLOAT IN ITS PARAGRAPH'S
		// max-content: `ab` and the float side by side, 89.015625pt, so the
		// container's background starts at 478.125 - 89.015625, the float
		// fits beside `ab` and the line moves past it, to 389.109375 + 75.
		// THE TEXT ALONE CANNOT TELL (the plan's own row): without the float
		// in the paragraph's size the container is `ab` wide, the float drops
		// a line, and `ab` lands at 478.125 - 14.015625 -- the same x.
		{
			body := `<div style="float:right;background-color:#00ff00"><p style="width:auto">ab` +
				ifl + `</p></div>`
			x0, _, _, ok := rectOf(body)
			got := "no fill"
			if ok {
				got = fmt.Sprint(x0, " ", first(body))
			}
			check("and a paragraph's intrinsic width counts its inline float",
				got, "389.109375 464.109375 607.08984375")
		}
		// AND THE FIRST LINE'S `text-indent` PRECEDES A FLOAT AT ITS START:
		// a 350px (262.5pt) float fits a 300pt line alone, and not after a
		// 100px (75pt) indent, so it drops one 15pt line.
		{
			wide := `<span style="float:left;width:350px;height:50px;background-color:#00ff00"></span>`
			_, yPlain, _, ok1 := rectOf(`<p>` + wide + `ab</p>`)
			_, yIndent, _, ok2 := rectOf(`<p style="text-indent:100px">` + wide + `ab</p>`)
			got := "no fill"
			if ok1 && ok2 {
				got = fmt.Sprint(yPlain - yIndent)
			}
			check("and the first line's text-indent comes before the float",
				got, "15")
		}
		// AN INLINE FLOAT WITH TEXT OF ITS OWN is its own paragraph, drawn
		// once and in its own box: `x` at the float's corner, `ab` past it.
		check("and an inline float's own text is drawn in the float",
			fmt.Sprint(tms(`<p><span style="float:left;width:100px;font:16px A;line-height:20px">x</span>ab</p>`)),
			"[[0 607.08984375] [75 607.08984375] [81.6796875 607.08984375]]")
		// AND ITS BACKGROUND IS PAINTED ONCE, at step 5 as a float -- not
		// again in its paragraph's line boxes as an inline box's would be.
		check("and an inline float's background is painted once",
			fmt.Sprint(len(regexp.MustCompile(` m\n`).FindAll(dtDoc(`<p><span style="float:left;`+
				`width:100px;height:50px;background-color:#00ff00"></span>ab</p>`), -1))),
			"1")
		{
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			g := nomeapi.New(cfg)
			d := g.Expand(`<html><head><style>` + fontCSS +
				`body{margin:0;display:contents}p{font:16px A;line-height:20px;width:400px;margin:0}` +
				`</style></head><body><p>ab ` + ifl + long + `</p></body></html>`)
			d.Resolve(g)
			pr := g.Project(d, nomeapi.Medium{
				Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
				Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
			})
			check("and a document with an inline float settles in at most three rounds",
				fmt.Sprint(pr.Settled(), pr.Rounds() <= 3), "true true")
		}

		// --- BIDI S3: RIGHT-TO-LEFT TEXT IS DRAWN IN VISUAL ORDER. `glyphsAt`
		// lists every glyph of the first page as `id@x` (x in LU from the page
		// area's left), and every fill as `Fx`, in display-list order. The
		// face is LiberationSansBold (upem 2048) at 32px, so in LU: a 1139,
		// b 1251, space 569, alef 1397, bet 1311, gimel 981, `(` 682, `1`
		// 1139; glyph ids a 68, b 69, space 3, alef 1280, bet 1281, gimel
		// 1282, `(` 11, `)` 12, `1` 20. Every row but one says `text-align:
		// left`, so a line starts at nought whatever its direction.
		{
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			g := nomeapi.New(cfg)
			glyphsAt := func(body string) string {
				d := g.Expand(`<html><head><style>` + fontCSS +
					`body{margin:0;display:contents}` +
					`p{font:32px A;line-height:40px;width:400px;margin:0}` +
					`</style></head><body>` + body + `</body></html>`)
				d.Resolve(g)
				pr := g.Project(d, nomeapi.Medium{
					Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
					Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
				})
				if pr.Pages() == 0 {
					return "no pages"
				}
				tape := port.NewCells()
				pr.DisplayList(g, d, 0, tape)
				var ops []string
				for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
					switch displaylist.DlOp(tape, at) {
					case displaylist.DlFill():
						pa := displaylist.DlFillPathAt(tape, at)
						ops = append(ops, fmt.Sprint("F", port.CellsAt(tape, pa+2)))
					case displaylist.DlGlyphs():
						for k := int32(0); k < displaylist.DlGlyphCount(tape, at); k++ {
							ops = append(ops, fmt.Sprint(displaylist.DlGlyphId(tape, at, k), "@",
								displaylist.DlGlyphX(tape, at, k)))
						}
					}
				}
				return strings.Join(ops, " ")
			}
			const l, rl = `text-align:left`, `direction:rtl;text-align:left`
			p := func(css, text string) string {
				return glyphsAt(`<p style="` + css + `">` + text + `</p>`)
			}
			// A HEBREW WORD IS DRAWN RIGHT TO LEFT, even in a left-to-right
			// paragraph: its characters resolve to level one and L2 reverses
			// them. It was drawn in logical order, alef at the left.
			check("bidi: a Hebrew word is drawn right to left",
				p(l, `אבג`), "1282@0 1281@981 1280@2292")
			// ... AND ONLY THE HEBREW, in a left-to-right paragraph.
			check("bidi: and Latin before it keeps its place in a left-to-right paragraph",
				p(l, `ab אבג`), "68@0 69@1139 3@2390 1282@2959 1281@3940 1280@5251")
			// A RIGHT-TO-LEFT PARAGRAPH puts its first word at the right: the
			// space between is at the paragraph's level, one.
			check("bidi: a right-to-left paragraph puts its first word at the right",
				p(rl, `ab אבג`), "1282@0 1281@981 1280@2292 3@3689 68@4258 69@5397")
			// ... WHICH `text-align: start` ALIGNS RIGHT: the same order, the
			// line's 6648 moved to end at 25600.
			check("bidi: and start-aligned it ends at the right edge",
				p(`direction:rtl`, `ab אבג`),
				"1282@18952 1281@19933 1280@21244 3@22641 68@23210 69@24349")
			// LATIN ALONE IN A RIGHT-TO-LEFT PARAGRAPH IS LEVEL TWO, one run,
			// and keeps its order -- the guard on every existing rtl row.
			check("bidi: Latin alone in a right-to-left paragraph keeps its order",
				p(rl, `ab`), "68@0 69@1139")
			// EUROPEAN DIGITS AFTER HEBREW are level two, left to right inside
			// a right-to-left line (W7 leaves them EN, I2 raises them) --
			// and, being Common, in the Hebrew script run (script S2), so
			// shaped as `hebr`, where Liberation does not kern `11` (it was
			// kerned by 113 when every run was `latn`; `hb-shape` on the
			// whole string agrees: 1139 each).
			check("bidi: digits keep their order inside a right-to-left line",
				p(rl, `א 11`), "20@0 20@1139 3@2278 1280@2847")
			// EACH LINE IS REORDERED ON ITS OWN, after the break: the first
			// line's bet-alef, the second's bet-gimel, each from nought. A
			// whole-paragraph reorder, or one that reached past the line's
			// visible end, draws another order.
			check("bidi: each line is reordered on its own",
				p(`width:60px;`+l, `אב גב`), "1281@0 1280@1311 1281@0 1282@1311")
			// `unicode-bidi: bidi-override` ON THE PARAGRAPH forces every
			// character to its direction: Latin drawn backwards.
			check("bidi: bidi-override on the paragraph draws Latin backwards",
				p(rl+`;unicode-bidi:bidi-override`, `ab`), "69@0 68@1251")
			// `unicode-bidi: plaintext` takes the paragraph's direction from
			// its first strong character (P2/P3): bet here, so right to left,
			// though `direction` says ltr.
			check("bidi: plaintext takes the direction from the text",
				p(l+`;unicode-bidi:plaintext`, `אב ab`), "68@0 69@1139 3@2390 1281@2959 1280@4270")
			// PAIRED BRACKETS ARE MIRRORED (L4) where N0 makes them R: the
			// glyph drawn at the left is `(`, which is how `)` looks in a
			// right-to-left run.
			check("bidi: a right-to-left bracket pair is drawn mirrored",
				p(rl, `א(ב)`), "11@0 1281@682 12@1993 1280@2675")
			// AN ATOMIC INLINE IS PLACED IN VISUAL ORDER: bet, the 20px box,
			// alef -- the box's fill at bet's advance, where it was at
			// alef's. Listed in paint order: alef's text box, the box,
			// bet's text box.
			check("bidi: an atomic inline sits in visual order",
				p(rl, `א<span style="display:inline-block;width:20px;height:10px;`+
					`background-color:#00ff00"></span>ב`), "1280@2591 F1311 1281@0")
			// AND A JUSTIFIED RIGHT-TO-LEFT LINE is stretched in visual
			// order: its leftmost glyph at nought, its rightmost ending at
			// the 6400 the paragraph is wide (alef, 1397, at 5003); the last
			// line is not stretched and ends at the right edge.
			check("bidi: a justified right-to-left line is stretched in visual order",
				p(`direction:rtl;text-align:justify;width:100px`, `אב גב גב`),
				"1281@0 1282@1311 3@2292 1281@3692 1280@5003 1281@4108 1282@5419")
			// --- bidi S4: `unicode-bidi` ON AN INLINE is the explicit
			// controls css-writing-modes-3 §2.4.2 makes it, added to a
			// virtual copy of the text. Each row lists its text boxes in
			// paint order (alef's, the span's, gimel's).
			span := func(css, text string) string {
				return `<span style="` + css + `">` + text + `</span>`
			}
			// AN ISOLATE IS ONE NEUTRAL TO ITS NEIGHBOURS: between alef and
			// gimel it resolves R, so the line is one right-to-left run and
			// `b` sits between them as drawn -- gimel, b, alef. It was alef,
			// b, gimel: `unicode-bidi` on an inline was read by nothing.
			check("bidi: an isolate between two Hebrew letters joins their run",
				p(l, `א`+span(`unicode-bidi:isolate`, `b`)+`ג`), "1280@2232 69@981 1282@0")
			// `bidi-override` ON AN INLINE is RLO ... PDF: its Latin drawn
			// backwards, the text after it in place.
			check("bidi: bidi-override on an inline draws its Latin backwards",
				p(l, span(`direction:rtl;unicode-bidi:bidi-override`, `ab`)+` c`),
				"69@0 68@1251 3@2390 70@2959")
			// EMBED AND ISOLATE DIFFER AT THE BOUNDARY: after RLE the hyphen
			// sees the embedding's level-one eos and resolves R, so it moves
			// with alef; an RLI is a neutral itself and the hyphen, between
			// alef and the paragraph's end, resolves L and stays put.
			check("bidi: a neutral before an rtl embedding takes its direction",
				p(l, `א-`+span(`direction:rtl;unicode-bidi:embed`, `ב`)),
				"16@1311 1280@1993 1281@0")
			check("bidi: a neutral before an rtl isolate does not",
				p(l, `א-`+span(`direction:rtl;unicode-bidi:isolate`, `ב`)),
				"1280@0 16@1397 1281@2079")
			// `direction` ALONE ON AN INLINE DOES NOTHING (css-writing-modes-3
			// §2.4.2: `normal` adds no control), so this is `א-ב` as text.
			check("bidi: direction on an inline with unicode-bidi normal has no effect",
				p(l, `א-`+span(`direction:rtl`, `ב`)), "16@1311 1280@1993 1281@0")
			// NESTED: an ltr isolate inside an rtl one keeps `-c` in its own
			// order (the hyphen at sos L), where without the inner isolate
			// it resolves R between bet and c and is drawn after c.
			check("bidi: a nested isolate resolves on its own",
				p(l, `a`+span(`direction:rtl;unicode-bidi:isolate`,
					`ב`+span(`direction:ltr;unicode-bidi:isolate`, `-c`))),
				"68@0 1281@2960 16@1139 70@1821")
			// AN ISOLATE'S CONTROLS ARE CHARACTERS OF THE LINE: on the first
			// line the LRI, at level nought, keeps alef (1) and b (2) apart,
			// so alef stays at the left; each paragraph closes the isolate
			// before its `<br>` and the next opens it again.
			check("bidi: an isolate's control separates the runs either side of it",
				p(l, `א`+span(`unicode-bidi:isolate`, `b<br>c`)+`ג`),
				"1280@0 69@1397 70@0 1282@1139")
			// ... AND THE SECOND PARAGRAPH IS STILL INSIDE THE INLINE: the
			// rtl isolate reopened after the `<br>` puts the hyphen at R
			// before its end, drawn left of b.
			check("bidi: an isolate broken by a paragraph reopens after it",
				p(l, span(`direction:rtl;unicode-bidi:isolate`, `א<br>b-`)+`c`),
				"1280@0 16@0 69@682 70@1933")
			// A SOFT WRAP INSIDE AN ISOLATE: each line reordered on its own
			// with the controls' level (one, between two R) joining the run.
			check("bidi: an isolate wrapped across two lines",
				p(`width:60px;`+l, `א`+span(`unicode-bidi:isolate`, `b c`)+`ג`),
				"1280@1251 69@0 70@981 1282@0")
			// THE UA SHEET'S `bdi` IS `isolate`, and `bdo` `isolate-override`.
			check("bidi: bdi isolates",
				p(l, `א<bdi>b</bdi>ג`), "1280@2232 69@981 1282@0")
			check("bidi: bdo overrides",
				p(l, `<bdo style="direction:rtl">ab</bdo> c`), "69@0 68@1251 3@2390 70@2959")
			// THE `dir` ATTRIBUTE NOW MAPS TO `direction` (D1024): the UA
			// sheet's own two `:dir()` rules still do not parse -- nome
			// computes no element's directionality, so `:dir()` stays on
			// `bb ua`'s unparsed list -- but an explicit `dir=ltr`/`dir=rtl`
			// is a literal VALUE `[dir=ltr i]`/`[dir=rtl i]` reads without
			// it, and `dir=auto` maps to `unicode-bidi: plaintext`, HTML's
			// own documented approximation: the strong-character scan
			// `plaintext` already runs per paragraph (D1020/D1022) IS the
			// directionality algorithm's P2/P3.
			pd := func(dir, text string) string {
				return glyphsAt(`<p dir="` + dir + `" style="` + l + `">` + text + `</p>`)
			}
			check("bidi: a dir=rtl paragraph matches its direction:rtl equivalent",
				pd("rtl", `אבג ab`), p(rl, `אבג ab`))
			check("bidi: dir is compared ascii-case-insensitively, like the rest of the sheet",
				pd("RTL", `אבג ab`), p(rl, `אבג ab`))
			// A LONE STRONG CHARACTER'S own level converges to the same
			// value whether its isolate is forced ltr or rtl (X5a/X5b/X6:
			// the least odd integer greater than an even OR an odd base
			// below it is the same odd number), so `isolate` alone cannot
			// tell `dir=rtl` apart from no `dir` at all -- this row is
			// confirmation, not a regression test for this commit: the
			// mapping does not disturb it either way.
			check("bidi: a dir=rtl span still isolates (unaffected, like plain unicode-bidi:isolate)",
				p(l, `א-<span dir="rtl">ב</span>`), "1280@0 16@1397 1281@2079")
			// `unicode-bidi: embed` (unlike `isolate`) LEAKS its direction
			// to a neutral neighbor, which IS sensitive to `direction` --
			// so overriding the sheet's isolate default back to `embed`
			// isolates (so to speak) exactly what `dir="rtl"` contributes:
			// matches the existing `direction:rtl;unicode-bidi:embed` row.
			check("bidi: a dir=rtl embed leaks its direction through the dir attribute",
				p(l, `א-<span dir="rtl" style="unicode-bidi:embed">ב</span>`),
				"16@1311 1280@1993 1281@0")
			check("bidi: bdo's own dir attribute reverses, like its explicit direction:rtl twin",
				p(l, `<bdo dir="rtl">ab</bdo>`), "69@0 68@1251")
			check("bidi: dir=auto picks its direction from the text, like unicode-bidi:plaintext",
				pd("auto", `אב ab`), p(l+`;unicode-bidi:plaintext`, `אב ab`))
			// `plaintext` ON AN INLINE is FSI ... PDI: bet makes it rtl.
			check("bidi: plaintext on an inline takes its direction from its text",
				p(l, `a `+span(`unicode-bidi:plaintext`, `ב c`)),
				"68@0 3@1139 70@1708 3@2847 1281@3416")
			check("bidi: isolate-override on an inline",
				p(l, `a `+span(`direction:rtl;unicode-bidi:isolate-override`, `bc`)+` d`),
				"68@0 3@1139 70@1708 69@2847 3@4098 71@4667")
			// THE PARAGRAPH'S OVERRIDE STOPS AT AN INLINE'S CONTROL, which
			// resets the override status: `a` forced R, `bc` left to right.
			check("bidi: a paragraph's override does not reach into an isolate",
				p(rl+`;unicode-bidi:bidi-override`, `a`+span(`direction:ltr;unicode-bidi:isolate`, `bc`)),
				"68@2390 69@0 70@1251")
		}

		// --- BIDI S5: A DECORATION OR A LINK IS DRAWN ONCE PER VISUAL
		// PIECE, not once across the whole box. `pa-run-pieces-v` cuts a
		// box's glyphs at every visual interruption -- bidi S1/S4 can put
		// a character that is NOT the box's own between two that ARE,
		// without moving it out of the box's own LOGICAL run -- where
		// `pa-run-extent-v`'s single extent used to draw one stroke or one
		// rectangle across the gap, covering glyphs that are not the
		// box's own.
		{
			// א IS NOT IN THE `<u>`: the box owns `ב`, the space and `c`.
			// Levels 1,1,0,0 reorder the line to `ב א` [space] `c` (the
			// level-one run reverses, the level-zero run does not), so the
			// underline's own glyphs -- `ב`, then the space and `c` -- are
			// split by `א` into two visually contiguous pieces.
			strokeXs := func(pdf []byte) []string {
				var xs []string
				for _, m := range regexp.MustCompile(
					`([0-9.]+) [0-9.]+ m\n[0-9.]+ [0-9.]+ l\n([0-9.]+) [0-9.]+ l\n`).
					FindAllSubmatch(pdf, -1) {
					xs = append(xs, string(m[1])+".."+string(m[2]))
				}
				return xs
			}
			xs := strokeXs(dtDoc(`<p>א<u>ב c</u></p>`))
			check("bidi: a decoration is drawn once per visual piece, not spanning the gap",
				fmt.Sprint(len(xs)), "2")
			check("bidi: and the two pieces do not touch -- א's glyph sits in the gap",
				fmt.Sprint(xs[0] != xs[1]), "true")
			check("bidi: and an ltr control still draws a single stroke",
				fmt.Sprint(len(strokeXs(dtDoc(`<p>ab <u>cd</u></p>`)))), "1")
			// THE SAME SPLIT, A LINK: `<a>`'s own glyphs are `ב c`, split by
			// `א` the same way, so it is two `/Subtype /Link` rectangles
			// and not one spanning a character that is not its own.
			check("bidi: a link is drawn as two rectangles when a reorder splits its text",
				fmt.Sprint(bytes.Count(dtDoc(`<p>א<a href="x">ב c</a></p>`),
					[]byte("/Subtype /Link"))), "2")
			check("bidi: and an ltr control still draws a single link rectangle",
				fmt.Sprint(bytes.Count(dtDoc(`<p>ab <a href="x">cd</a></p>`),
					[]byte("/Subtype /Link"))), "1")
		}

		// --- SCRIPT S2: A RUN IS SHAPED WITH ITS OWN SCRIPT'S TAG. Each
		// shaping run ends at a face, a level AND a script boundary and is
		// shaped with `sc-ot-tag` of its script -- it was `latn` for every
		// run, so the Arabic shaper never saw Arabic and face B drew every
		// letter isolated (beh 10 with its dot 214 at 840, alef 4, lam 58,
		// each listed below as the row's old value). Face B is the Noto Sans
		// Arabic subset, upem 1000, at 32px: an advance in LU is its font
		// units times 2.048, each rounded. Listed `id@x` like `glyphsAt`;
		// every expected value is `hb-shape --font-file=test/fonts/
		// NotoSansArabicSubset.ttf --script=arab --direction=rtl`, whose
		// glyphs are in visual order. Beh: isolated 10 (993), final 11
		// (1093), medial 12 (343), initial 14 (269); final alef 5 (291).
		{
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				if strings.HasSuffix(u, "/ar.ttf") {
					return resources.Outcome{Kind: resources.Found, Bytes: arabic}
				}
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			g := nomeapi.New(cfg)
			arGlyphs := func(css, text string) string {
				d := g.Expand(`<html><head><style>` + fontCSS +
					`@font-face{font-family:B;src:url(ar.ttf)}` +
					`body{margin:0;display:contents}` +
					`p{font:32px B;line-height:40px;width:400px;margin:0;text-align:left}` +
					`</style></head><body><p style="` + css + `">` + text + `</p></body></html>`)
				d.Resolve(g)
				pr := g.Project(d, nomeapi.Medium{
					Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
					Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
				})
				if pr.Pages() == 0 {
					return "no pages"
				}
				tape := port.NewCells()
				pr.DisplayList(g, d, 0, tape)
				var ops []string
				for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
					if displaylist.DlOp(tape, at) == displaylist.DlGlyphs() {
						for k := int32(0); k < displaylist.DlGlyphCount(tape, at); k++ {
							ops = append(ops, fmt.Sprint(displaylist.DlGlyphId(tape, at, k), "@",
								displaylist.DlGlyphX(tape, at, k)))
						}
					}
				}
				return strings.Join(ops, " ")
			}
			// TWO BEHS JOIN: final at the left, initial at the right, each
			// dot moved to its own form's anchor. Was `214@840 10@0 214@2874
			// 10@2034`, two isolated.
			check("script: two behs join, final and initial",
				arGlyphs(``, "\u0628\u0628"), "214@793 11@0 214@2301 14@2238")
			// THREE: final, medial, initial.
			check("script: three behs join, final, medial and initial",
				arGlyphs(``, "\u0628\u0628\u0628"),
				"214@793 11@0 214@2431 12@2238 214@3003 14@2940")
			// ALEF JOINS ONLY TO ITS RIGHT: beh-alef join (initial beh, final
			// alef), and the beh after alef stands isolated.
			check("script: alef breaks the join after it",
				arGlyphs(``, "\u0628\u0627\u0628"),
				"214@840 10@0 5@2034 214@2693 14@2630")
			// A SPACE IS COMMON and stays in the Arabic run, but does not
			// join: two isolated behs, as they always were -- a guard.
			check("script: a space between two behs leaves both isolated",
				arGlyphs(``, "\u0628 \u0628"),
				"214@840 10@0 1@2034 214@3406 10@2566")
			// A ZERO-WIDTH JOINER makes a lone beh initial. In a
			// right-to-left paragraph, where the joiner's level is the
			// beh's: in a left-to-right one it resolves to level nought and
			// ends the run, so the beh never sees it (parked, with every
			// other joining context across a run's edge). `hb-shape` also
			// lists the joiner itself, `1@0` at no advance: hidden, so never
			// drawn.
			check("script: a zero-width joiner after a beh makes it initial",
				arGlyphs(`direction:rtl`, "\u0628\u200d"), "214@63 14@0")
			// AND IN A LEFT-TO-RIGHT PARAGRAPH TOO: the joiner is BN, removed
			// by X9, so its level is the implementation's to assign (UAX #9
			// 5.2) -- nome gives a removed character the resolved level of
			// the one before it (else after), so it no longer resolves to
			// nought, splits the run and leaves the beh isolated. Was
			// `214@840 10@0`.
			check("script: a zero-width joiner joins in a left-to-right paragraph",
				arGlyphs(``, "\u0628\u200d"), "214@63 14@0")
			// A ZERO-WIDTH NON-JOINER BREAKS THE JOIN, in either direction:
			// two isolated behs, the second (logical) one leftmost.
			check("script: a zero-width non-joiner leaves both behs isolated",
				arGlyphs(``, "\u0628\u200c\u0628"),
				"214@840 10@0 214@2874 10@2034")
			check("script: a zero-width non-joiner breaks the join right to left",
				arGlyphs(`direction:rtl`, "\u0628\u200c\u0628"),
				"214@840 10@0 214@2874 10@2034")
			// LAM-ALEF: `rlig` substitutes both (6, 63; without `rlig` they
			// are 5 and 62). Was `4@0 58@487`.
			check("script: lam-alef takes its required ligature forms",
				arGlyphs(``, "\u0644\u0627"), "6@0 63@743")
			// GUARDS: Latin in face A is shaped as before, as `latn`.
			check("script: Latin in face A is unchanged",
				arGlyphs(`font-family:A`, `ab`), "68@0 69@1139")
			// A SCRIPT BOUNDARY ALONE ENDS A RUN: a left-to-right
			// `bidi-override` puts every character at level nought, and face
			// A draws both, so only the script splits `א` from `a11` --
			// Hebrew, then Latin, whose `11` kerns (1026) as `latn` and not
			// as `hebr` (1139), the Hebrew run's tag.
			check("script: a script boundary alone ends a shaping run",
				arGlyphs(`font-family:A;direction:ltr;unicode-bidi:bidi-override`,
					"\u05d0a11"), "1280@0 68@1397 20@2536 20@3562")
			// LATIN FORCED RIGHT TO LEFT IS SHAPED IN ITS OWN DIRECTION, ITS
			// GRAPHEMES REVERSED, as HarfBuzz's `hb_ensure_native_direction`
			// does: `hb-shape --script=latn --direction=rtl` on `AV` kerns the
			// VISUAL pair `VA` and puts the kern on V (1214, A unkerned 1479).
			// Was `57@0 36@1366`, the logical pair kerned on A.
			check("script: Latin forced right to left kerns its visual pair",
				arGlyphs(`font-family:A;direction:rtl;unicode-bidi:bidi-override`,
					"AV"), "57@0 36@1214")
			// and `a11` (D1027's finding): `1026,1139` and not `1139,1026`.
			check("script: digits forced right to left kern as HarfBuzz does",
				arGlyphs(`font-family:A;direction:rtl;unicode-bidi:bidi-override`,
					"a11"), "20@0 20@1026 68@2165")
		}

		// --- P3.13 b-lite: A FLOAT THAT DOES NOT FIT MOVES TO THE NEXT PAGE.
		// Pages of 100px (6400) here, so a 40px float after 80px of flow
		// crosses the page's end. Each page reads as its display list: `F`
		// a fill's first point, `G` a glyph run's first glyph, in LU (1/64
		// px) from the page area's top left. Only the float is filled.
		{
			cfg := nomeapi.NewConfig()
			cfg.BaseURL = "https://example.org/t/"
			cfg.Resolver("https", func(u string) resources.Outcome {
				return resources.Outcome{Kind: resources.Found, Bytes: realFont}
			})
			g := nomeapi.New(cfg)
			paged := func(body string) string {
				d := g.Expand(`<html><head><style>` + fontCSS +
					`body{margin:0;display:contents}div{margin:0}` +
					`p{font:16px A;line-height:20px;width:400px;margin:0}` +
					`</style></head><body>` + body + `</body></html>`)
				d.Resolve(g)
				pr := g.Project(d, nomeapi.Medium{
					Inline: 40800, FirstRoom: 6400, NextRoom: 6400,
					Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
				})
				var pages []string
				for pg := int32(0); pg < pr.Pages(); pg++ {
					tape := port.NewCells()
					pr.DisplayList(g, d, pg, tape)
					var ops []string
					for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
						switch displaylist.DlOp(tape, at) {
						case displaylist.DlFill():
							pa := displaylist.DlFillPathAt(tape, at)
							ops = append(ops, fmt.Sprint("F", port.CellsAt(tape, pa+2), ",",
								port.CellsAt(tape, pa+3)))
						case displaylist.DlGlyphs():
							ops = append(ops, fmt.Sprint("G", displaylist.DlGlyphX(tape, at, 0), ",",
								displaylist.DlGlyphY(tape, at, 0)))
						}
					}
					pages = append(pages, strings.Join(ops, " "))
				}
				return strings.Join(pages, " | ")
			}
			bfl := func(h string) string {
				return `<div style="float:left;width:50px;height:` + h +
					`;background-color:#00ff00"></div>`
			}
			ifl50 := `<span style="float:left;width:50px;height:50px;background-color:#00ff00"></span>`
			// A BLOCK-LEVEL FLOAT whose margin box would end 20px past the
			// page goes to the next page's top, and the paragraph after it
			// stays on this one, at the column's own edge: nothing bands it,
			// since the float is not here. Placed in place it was `F0,5120`
			// with `ab` at 3200.
			check("a float that would cross the page's end moves to the next page's top",
				paged(`<div style="height:80px"></div>`+bfl("40px")+`<p>ab</p>`),
				"G0,6115 | F0,0")
			// AND ONE THAT FITS STAYS, the control: 20px of flow, a 40px
			// float, and `ab` beside it.
			check("and one that fits stays where it is",
				paged(`<div style="height:20px"></div>`+bfl("40px")+`<p>ab</p>`),
				"F0,1280 G3200,2275")
			// AN INLINE FLOAT TOO: anchored on `ab`'s line at 60px, 50px
			// tall. `ab` and the paragraph after it stay on page one,
			// neither narrowed, and page two holds the float alone -- the
			// paragraph that deferred it ENDED, so it gets no fragment there
			// (one would draw its text a second time).
			check("and so does an inline float, its paragraph's text staying behind",
				paged(`<div style="height:60px"></div><p>`+ifl50+`ab</p><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0")
			// ... FROM INSIDE A BLOCK THAT ENDS ON PAGE ONE, which carries
			// on past its end to place it.
			check("and from a paragraph inside a block that ends on page one",
				paged(`<div style="height:60px"></div><div><p>`+ifl50+`ab</p></div><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0")
			// THE TEXT AFTER A DEFERRED FLOAT IS NOT NARROWED, and a float
			// after it goes with it (§9.5.1 rule 6: no higher than an earlier
			// float) though its 10px would fit: side by side on page two.
			check("and the text after a deferred float is not narrowed, a later float following it",
				paged(`<div style="height:60px"></div>`+bfl("50px")+bfl("10px")+`<p>ab</p><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0 F3200,0")
			// AND WHAT REACHES THE NEXT PAGE WRAPS IT: `ef` no longer fits
			// page one and starts beside the float at page two's top.
			check("and the next page's content wraps the deferred float",
				paged(`<div style="height:60px"></div><div>`+bfl("50px")+
					`<p>ab</p><p>cd</p></div><p>ef</p>`),
				"G0,4835 G0,6115 | F0,0 G3200,995")
			// A FLOAT TALLER THAN A PAGE, AT ITS TOP, OVERFLOWS IN PLACE:
			// the next page is no taller, so moving it would only empty
			// this one. `ab` beside it, one page.
			check("and a float taller than the page at its top overflows in place",
				paged(bfl("150px")+`<p>ab</p>`), "F0,0 G3200,995")
			// --- RULE 6 ACROSS SIBLINGS: A DEFERRED FLOAT HOLDS BACK EVERY
			// LATER FLOAT OF ITS FORMATTING CONTEXT, not only those in its
			// own box's walk. A 50px float deferred from one div at 60px; a
			// 10px float in a LATER div would fit beside `ab` at 60px (it
			// was `F0,3840 G640,4835`), and goes to page two beside the
			// first instead, the text staying behind unnarrowed.
			check("a deferred float holds back a later sibling box's float",
				paged(`<div style="height:60px"></div><div>`+bfl("50px")+`</div><div>`+
					bfl("10px")+`<p>ab</p></div><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0 F3200,0")
			// ... A DEEPER ONE, in a later sibling's own child.
			check("and a float nested deeper in a later sibling",
				paged(`<div style="height:60px"></div><div>`+bfl("50px")+`</div><div><div>`+
					bfl("10px")+`<p>ab</p></div></div><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0 F3200,0")
			// ... AND AN INLINE FLOAT in a later paragraph.
			check("and an inline float in a later paragraph",
				paged(`<div style="height:60px"></div><div>`+bfl("50px")+`</div><p>`+
					`<span style="float:left;width:50px;height:10px;background-color:#00ff00"></span>`+
					`ab</p><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0 F3200,0")
			// A BOX THAT ESTABLISHES ITS OWN CONTEXT IS NOT HELD: its float
			// is no float of the outer context, so it stays on page one and
			// `ab` wraps it there.
			check("but a float in a nested formatting context stays",
				paged(`<div style="height:60px"></div><div>`+bfl("50px")+
					`</div><div style="overflow:hidden">`+bfl("10px")+`<p>ab</p></div><p>cd</p>`),
				"F0,3840 G3200,4835 G0,6115 | F0,0")
			// AND WITH NOTHING DEFERRED NOTHING IS HELD: two sibling divs'
			// floats side by side on one page.
			check("and with nothing deferred sibling floats sit side by side",
				paged(`<div>`+bfl("20px")+`</div><div>`+bfl("10px")+`<p>ab</p></div>`),
				"F0,0 F3200,0 G6400,995")
			// --- A `break-inside: avoid` SIBLING STILL DEFERS ITS FLOAT. It is
			// measured with no room, and a measure pass never defers; the
			// layout again WITH the room was asked only where a break inside
			// it was allowed. One that fits is laid out again with the room
			// too -- nothing in it breaks, since it fits -- so its 50px float
			// goes to page two and `ab` stays on page one, unnarrowed (it was
			// `F0,3840 G3200,4835`, the float crossing the page's end).
			bia := `<div style="break-inside:avoid">`
			check("a break-inside: avoid sibling's float that would cross the page's end moves on",
				paged(`<div style="height:60px"></div>`+bia+bfl("50px")+`<p>ab</p></div><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0")
			// ... AND THE CONTROL, the same box free to break: unchanged.
			check("and the same without break-inside, unchanged",
				paged(`<div style="height:60px"></div><div>`+bfl("50px")+`<p>ab</p></div><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0")
			// ... AND HELD BACK BY AN EARLIER DEFERRED FLOAT (D988): its 10px
			// would fit beside `ab` (it was `F0,3840 G640,4835`), and goes to
			// page two beside the first.
			check("and a break-inside: avoid sibling's float held back by an earlier deferred one",
				paged(`<div style="height:60px"></div><div>`+bfl("50px")+`</div>`+bia+
					bfl("10px")+`<p>ab</p></div><p>cd</p>`),
				"G0,4835 G0,6115 | F0,0 F3200,0")
			// A `break-inside: avoid` SIBLING THAT DOES NOT FIT goes whole to
			// page two, its float at that page's top with it, the text wrapping
			// it there.
			check("and one that does not fit goes whole to the next page, its float with it",
				paged(`<div style="height:60px"></div>`+bia+bfl("30px")+
					`<p>ab</p><p>cd</p><p>ef</p></div>`),
				" | F0,0 G3200,995 G3200,2275 G0,3555")
			// --- P4.11 S3: A GRID BREAKS BETWEEN ROWS. Two 100px columns of
			// 40px rows (2560) on 100px pages: two rows fit a page, and a
			// third goes to the next, at its top.
			gi := `<div style="background-color:#00ff00"></div>`
			grid := func(style, items string) string {
				return `<div style="display:grid;grid-template-columns:100px 100px;grid-auto-rows:40px` +
					style + `">` + items + `</div>`
			}
			gi4 := gi + gi + gi + gi
			check("a grid breaks between rows: two rows on page one, the third on page two",
				paged(grid("", gi4+gi+gi)),
				"F0,0 F6400,0 F0,2560 F6400,2560 | F0,0 F6400,0")
			check("and a grid below 50px of content takes the one row that fits",
				paged(`<div style="height:50px"></div>`+grid("", gi4)),
				"F0,3200 F6400,3200 | F0,0 F6400,0")
			check("and a row line an item spans is no break: the grid moves whole",
				paged(`<div style="height:50px"></div>`+
					grid("", `<div style="background-color:#00ff00;grid-row:span 2"></div>`+gi4)),
				" | F0,0 F6400,0 F6400,2560 | F0,0 F6400,0")
			check("and a grid's own background is filled once per fragment",
				paged(grid(";background-color:#0000ff", gi4+gi+gi)),
				"F0,0 F0,0 F6400,0 F0,2560 F6400,2560 | F0,0 F0,0 F6400,0")
			// AND A ROW TOKEN IS NOT A CHILD INDEX: two items in rows 1 and 4
			// of one column, so the break after row 2 is a token (2) at the
			// child count -- which `bl-at-end` read as "ended with a float
			// pending" and walked on past an unfinished grid. Row 4's item and
			// the 10px block after the grid are on page two.
			check("and a grid with more rows than items still breaks between them",
				paged(`<div style="display:grid;grid-template-columns:100px;grid-auto-rows:40px">`+
					`<div style="background-color:#00ff00;grid-row:1"></div>`+
					`<div style="background-color:#00ff00;grid-row:4"></div></div>`+
					`<div style="height:10px;background-color:#00ff00"></div>`),
				"F0,0 | F0,2560 F0,5120")
			// --- P4.11 S4: BREAK VALUES. An item's `break-before` travels to
			// its row (css-grid-2 §13 rule 1): the third of four items asks
			// for one at line 1, which is legal, so the grid breaks exactly
			// there instead of fitting whole (it was `F0,0 F6400,0 F0,2560
			// F6400,2560`, unbroken).
			giForced := `<div style="background-color:#00ff00;grid-row:2;break-before:page"></div>`
			check("a forced break-before on an item travels to its row",
				paged(grid("", gi+gi+giForced+gi)),
				"F0,0 F6400,0 | F0,0 F6400,0")
			// AND A LINE A SPANNING ITEM BLOCKS IGNORES THE FORCE: the same
			// `break-after: page`, now on the item beside a `grid-row: span 2`
			// item, asks for a break at line 1 -- which the span forbids
			// (S1's `bl-grid-line-ok`). css-break-3 §4.3's rule for
			// monolithic content applies the same way to a break with no
			// legal line to land on: it "must therefore also be ignored", so
			// the grid breaks only where the 120px of rows alone doesn't fit
			// the 100px page -- after row 1, same as the plain
			// spanning-item case with no forced value at all.
			giAfter := `<div style="background-color:#00ff00;break-after:page"></div>`
			check("and a forced break a spanning item blocks is ignored, the room alone deciding",
				paged(grid("", `<div style="background-color:#00ff00;grid-row:span 2"></div>`+
					giAfter+gi+gi+gi)),
				"F0,0 F6400,0 F6400,2560 | F0,0 F6400,0")
			// AND `break-inside: avoid` ON THE GRID REFUSES THE ROW BREAK
			// ENTIRELY (`bl-inside-ok`, already generic over every box kind):
			// below 50px of content the same four items would break after
			// one row (it was `F0,3200 F6400,3200 | F0,0 F6400,0`), but
			// `avoid` means no re-layout against the room left is tried at
			// all, so the whole grid is deferred to the next page instead,
			// unbroken there.
			check("and break-inside: avoid on the grid moves it whole instead of breaking it",
				paged(`<div style="height:50px"></div>`+grid(";break-inside:avoid", gi4)),
				" | F0,0 F6400,0 F0,2560 F6400,2560")
			// --- P3.14/P4.11: A WRAPPING FLEX ROW BREAKS BETWEEN ITS LINES,
			// the grid's window read with lines for rows (css-flexbox-1 §10).
			// A 200px row of 100px-by-40px items wraps two to a line: two
			// lines fit a 100px page, and the third goes to the next.
			fi := `<div style="width:100px;height:40px;background-color:#00ff00"></div>`
			fi4 := fi + fi + fi + fi
			flex := func(style, items string) string {
				return `<div style="display:flex;flex-wrap:wrap;width:200px` + style + `">` +
					items + `</div>`
			}
			check("a wrapping flex row breaks between lines: two on page one, the third on page two",
				paged(flex("", fi4+fi+fi)),
				"F0,0 F6400,0 F0,2560 F6400,2560 | F0,0 F6400,0")
			// AND A MIDDLE FRAGMENT RESUMES AT A LINE AND STOPS AT ANOTHER:
			// five lines over three pages, and the block after the container
			// follows its last line on page three.
			check("and a flex row of five lines spans three pages, the block after it last",
				paged(flex("", fi4+fi4+fi+fi)+`<div style="height:10px;background-color:#00ff00"></div>`),
				"F0,0 F6400,0 F0,2560 F6400,2560 | F0,0 F6400,0 F0,2560 F6400,2560 | F0,0 F6400,0 F0,2560")
			// AND THE GAP AT THE BREAK IS TRUNCATED: with a 20px row-gap two
			// lines and the gap between them fill the page exactly, and the
			// third line starts page two at its top, not 20px down.
			check("and a row-gap at a line break is truncated",
				paged(flex(";row-gap:20px", fi4+fi+fi)),
				"F0,0 F6400,0 F0,3840 F6400,3840 | F0,0 F6400,0")
			check("and a flex row's own background is filled once per fragment",
				paged(flex(";background-color:#0000ff", fi4+fi+fi)),
				"F0,0 F0,0 F6400,0 F0,2560 F6400,2560 | F0,0 F0,0 F6400,0")
			check("and a flex row below 50px of content takes the one line that fits",
				paged(`<div style="height:50px"></div>`+flex("", fi4)),
				"F0,3200 F6400,3200 | F0,0 F6400,0")
			check("and a forced break-before on an item travels to its line",
				paged(flex("", fi+fi+`<div style="width:100px;height:40px;background-color:#00ff00;break-before:page"></div>`+fi)),
				"F0,0 F6400,0 | F0,0 F6400,0")
			check("and break-inside: avoid on the flex row moves it whole instead of breaking it",
				paged(`<div style="height:50px"></div>`+flex(";break-inside:avoid", fi4)),
				" | F0,0 F6400,0 F0,2560 F6400,2560")
			check("and a nowrap flex row is one line, never broken",
				paged(`<div style="height:50px"></div>`+flex(";flex-wrap:nowrap", fi4)),
				"F0,3200 F6400,3200 F12800,3200 F19200,3200")
			check("and a flex column stays monolithic",
				paged(`<div style="height:50px"></div>`+flex(";flex-direction:column", fi+fi)),
				" | F0,0 F0,2560")
			// --- P4.8 MULTICOL S3 (D1005): A MULTICOL CONTAINER POURS ITS
			// CHILDREN INTO COLUMNS, each child an atomic block (D326). A
			// 200px container with no gap and two columns: W = 100px = 6400.
			// Before the host read `column-*` every one of these stacked its
			// children in one column (4 items: `F0,0 F0,2560 | F0,0 F0,2560`).
			// D1217: a 40px block now breaks at a column's end as at a
			// page's (css-break-3 2, 5.3), and these rows are about pouring
			// ATOMIC children, so the children say `break-inside: avoid`
			// (rule 4); the D1217 rows below pin the split.
			mi := `<div style="height:40px;background-color:#00ff00;break-inside:avoid"></div>`
			mi4 := mi + mi + mi + mi
			mc := func(style, items string) string {
				return `<div style="width:200px;column-gap:0;` + style + `">` + items + `</div>`
			}
			check("a two-column container balances four 40px children two to a column",
				paged(mc("column-count:2", mi4)),
				"F0,0 F0,2560 F6400,0 F6400,2560")
			// AND SIX ON A 100px PAGE: the first fragment fills (only the
			// last is balanced, D327), two a column; the last two balance
			// one a column on page two.
			check("and six children fill page one's columns and balance the rest on page two",
				paged(mc("column-count:2", mi4+mi+mi)),
				"F0,0 F0,2560 F6400,0 F6400,2560 | F0,0 F6400,0")
			// AND BELOW 50px OF CONTENT one child a column fits the 50px
			// left; the other four balance on page two.
			check("and below 50px of content one child a column fits, the rest balanced on page two",
				paged(`<div style="height:50px"></div>`+mc("column-count:2", mi4+mi+mi)),
				"F0,3200 F6400,3200 | F0,0 F0,2560 F6400,0 F6400,2560")
			// AND `column-fill: auto` WITH A DEFINITE HEIGHT FILLS THE FIRST
			// COLUMN: two 40px children in an 80px container. The initial
			// value, `balance`, gives `F0,0 F6400,0`.
			check("and column-fill: auto fills the first column of a definite-height container",
				paged(mc("column-count:2;column-fill:auto;height:80px", mi+mi)),
				"F0,0 F0,2560")
			check("and column-fill's initial value balances the same container",
				paged(mc("column-count:2;height:80px", mi+mi)),
				"F0,0 F6400,0")
			// AND `column-width` ALONE COUNTS THE COLUMNS (§3.4): 300px of
			// 100px columns, no gap, is three.
			check("and column-width alone counts the columns",
				paged(`<div style="width:300px;column-width:100px;column-gap:0">`+mi+mi+mi+`</div>`),
				"F0,0 F6400,0 F12800,0")
			// AND WIDENS THEM TO USE THE SLACK: with a 20px gap only two fit,
			// each (300 - 20)/2 = 140px, the second at 160px = 10240.
			check("and column-width with a gap widens two columns to share the slack",
				paged(`<div style="width:300px;column-width:100px;column-gap:20px">`+mi+mi+`</div>`),
				"F0,0 F10240,0")
			// AND `column-gap: normal` IS 1em (css-multicol-1 §4.1): 16px, so
			// W = (200 - 16)/2 = 92px and the second column starts at 108px.
			check("and column-gap: normal is 1em",
				paged(`<div style="width:200px;column-count:2">`+mi+mi+`</div>`),
				"F0,0 F6912,0")
			// AND THE CONTAINER'S OWN BACKGROUND is filled once a fragment.
			check("and a multicol container's own background is filled once per fragment",
				paged(mc("column-count:2;background-color:#0000ff", mi4+mi+mi)),
				"F0,0 F0,0 F0,2560 F6400,0 F6400,2560 | F0,0 F0,0 F6400,0")
			// AND TEXT BREAKS IN ITS COLUMN: two paragraphs, one a column.
			check("and a paragraph in a column is drawn in that column",
				paged(mc("column-count:2;font:16px A;line-height:20px", `<div>ab</div><div>cd</div>`)),
				"G0,995 G6400,995")
			// AND AN EMPTY MULTICOL CONTAINER ESTABLISHES A BLOCK FORMATTING
			// CONTEXT (§2), so its own 20px margins do not collapse through it
			// (CSS 2.1 §8.3.1): the block after it is at 10 + 20 + 20 = 50px,
			// where a plain empty block's would be at 30px (`F0,0 F0,1920`).
			check("and an empty multicol container's margins do not collapse through it",
				paged(`<div style="height:10px;background-color:#00ff00"></div>`+
					`<div style="column-count:2;margin:20px 0"></div>`+
					`<div style="height:10px;background-color:#00ff00"></div>`),
				"F0,0 F0,3200")
			// AND A CONTAINER HOLDING TEXT DIRECTLY breaks it at the column
			// width (D1016: the text is an anonymous block child): two lines
			// of three words in a 100px column, which balanced stay in column
			// one (no break leaves two lines either side). It was one line at
			// the full 200px (`G0,995`).
			check("and a multicol container holding text directly breaks it at the column width",
				paged(mc("column-count:2;font:16px A;line-height:20px", `aa bb cc dd ee ff`)),
				"G0,995 G0,2275")
			// --- P4.8 MULTICOL S4: FORCED PAGE BREAKS INSIDE A MULTICOL
			// CONTAINER. A forced `page` break between two children caps the
			// page fragment there (`pc-page-end`), and a page CUT SHORT is not
			// the last page (D330): under `balance` it keeps the page's height,
			// so the two children before the break stay in column one. Before
			// this, the page value read only as a column break and all four
			// stayed on page one (`F0,0 F0,2560 F6400,0 F6400,2560`).
			mbp := `<div style="height:40px;background-color:#00ff00;break-before:page"></div>`
			mbc := `<div style="height:40px;background-color:#00ff00;break-before:column"></div>`
			check("a forced page break inside a multicol container ends the page there, unbalanced",
				paged(mc("column-count:2", mi+mi+mbp+mi)),
				"F0,0 F0,2560 | F0,0 F6400,0")
			check("and break-after: page on a child does the same",
				paged(mc("column-count:2", mi+`<div style="height:40px;background-color:#00ff00;break-after:page"></div>`+mi+mi)),
				"F0,0 F0,2560 | F0,0 F6400,0")
			// AND THE TWO KINDS STAY DISTINCT: five children, a page break
			// before the third, a column break before the fourth. Page one is
			// the first two, unbalanced; page two's column break only starts
			// column two, the third alone in column one (balanced without it:
			// `F0,0 F0,2560 F6400,0`). Before this, both read as column
			// breaks and page one took the third child in column two.
			check("and a column break and a page break in one container are different breaks",
				paged(mc("column-count:2", mi+mi+mbp+mbc+mi)),
				"F0,0 F0,2560 | F0,0 F6400,0 F6400,2560")
			// AND `break-inside: avoid` ON THE CONTAINER moves it whole: below
			// 50px of content its four children would otherwise take one a
			// column there (`F0,3200 F6400,3200 | F0,0 F6400,0`).
			check("and break-inside: avoid on a multicol container moves it whole to the next page",
				paged(`<div style="height:50px"></div>`+mc("column-count:2;break-inside:avoid", mi4)),
				" | F0,0 F0,2560 F6400,0 F6400,2560")
			// AND `break-inside: avoid` ON A CHILD keeps it whole, as on its
			// siblings (D1217; until then every child was atomic, D326) -- the
			// six-children row's answer exactly.
			check("and break-inside: avoid on a child in a column keeps it whole",
				paged(mc("column-count:2", mi+mi+`<div style="height:40px;background-color:#00ff00;break-inside:avoid"></div>`+mi+mi+mi)),
				"F0,0 F0,2560 F6400,0 F6400,2560 | F0,0 F6400,0")
			// --- P4.8 MULTICOL S5: COLUMN RULES (css-multicol-1 §4). A rule is
			// drawn in the middle of the gap between two adjacent columns that
			// BOTH have content, from the container's content edge to its
			// opposing one, and "just above the border of the multicol
			// container" -- after its own border, before its children. With a
			// 20px gap in 200px, W = 90px = 5760: the gap's middle is 100px =
			// 6400, so a 2px (128) rule's left edge is 6400 - 64 = 6336.
			// Before this no rule was drawn at all (`F0,0 F7040,0`).
			rule := ";column-gap:20px;column-rule:2px solid #000"
			check("a column rule is drawn centred in the gap, before the children",
				paged(mc("column-count:2"+rule, mi+mi)),
				"F6336,0 F0,0 F7040,0")
			check("and none where only one column has content",
				paged(mc("column-count:2"+rule, mi)),
				"F0,0")
			// THREE COLUMNS, 10px GAPS: W = (200 - 20)/3 = 60px, the gaps'
			// middles at 65px and 135px (4160, 8640), a 2px rule 64 left of each.
			check("and three full columns have two rules",
				paged(mc("column-count:3;column-gap:10px;column-rule:2px solid #000", mi+mi+mi)),
				"F4096,0 F8576,0 F0,0 F4480,0 F8960,0")
			check("and three columns of which two have content have one",
				paged(mc("column-count:3;column-gap:10px;column-rule:2px solid #000", mi+mi)),
				"F4096,0 F0,0 F4480,0")
			check("and column-rule-style: none draws none",
				paged(mc("column-count:2;column-gap:20px;column-rule:2px none #000", mi+mi)),
				"F0,0 F7040,0")
			// SOLID ONLY (D1012): a non-solid rule draws nothing yet -- parked,
			// rather than drawn as a solid line it is not.
			check("and a double column rule is not drawn yet",
				paged(mc("column-count:2;column-gap:20px;column-rule:6px double #000", mi+mi)),
				"F0,0 F7040,0")
			check("and a zero column-rule-width draws none",
				paged(mc("column-count:2;column-gap:20px;column-rule:0 solid #000", mi+mi)),
				"F0,0 F7040,0")
			// RTL MIRRORS THE RULES WITH THE COLUMNS (D1007): column one is the
			// right-hand 60px at 140px, column two at 70px, and the one rule
			// between them is at 135px -- where the ltr twin's is at 65px.
			check("and an rtl container's rules mirror with its columns",
				paged(`<div style="direction:rtl;width:200px;column-count:3;column-gap:10px;column-rule:2px solid #000">`+mi+mi+`</div>`),
				"F8576,0 F8960,0 F4480,0")
			// THE RULE'S HEIGHT IS THE FRAGMENT'S CONTENT HEIGHT, each fragment
			// its own: six children fill page one's 100px columns, and page
			// two's last two are balanced to 40px. `R x,y,w,h` per fill.
			rects := func(body string) string {
				d := g.Expand(`<html><head><style>` + fontCSS +
					`body{margin:0;display:contents}div{margin:0}` +
					`</style></head><body>` + body + `</body></html>`)
				d.Resolve(g)
				pr := g.Project(d, nomeapi.Medium{
					Inline: 40800, FirstRoom: 6400, NextRoom: 6400,
					Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
				})
				var pages []string
				for pg := int32(0); pg < pr.Pages(); pg++ {
					tape := port.NewCells()
					pr.DisplayList(g, d, pg, tape)
					var ops []string
					for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
						if displaylist.DlOp(tape, at) == displaylist.DlFill() {
							pa := displaylist.DlFillPathAt(tape, at)
							x, y := port.CellsAt(tape, pa+2), port.CellsAt(tape, pa+3)
							ops = append(ops, fmt.Sprint("R", x, ",", y, ",",
								port.CellsAt(tape, pa+6)-x, ",", port.CellsAt(tape, pa+7)-y))
						}
					}
					pages = append(pages, strings.Join(ops, " "))
				}
				return strings.Join(pages, " | ")
			}
			check("and a page-broken multicol container has a rule per fragment, at that fragment's height",
				rects(mc("column-count:2"+rule, mi4+mi+mi)),
				"R6336,0,128,6400 R0,0,5760,2560 R0,2560,5760,2560 R7040,0,5760,2560 R7040,2560,5760,2560"+
					" | R6336,0,128,2560 R0,0,5760,2560 R7040,0,5760,2560")
			// AND FROM THE CONTENT EDGE: 10px of padding moves the rule 10px
			// right and 10px down, and it is the content box's 40px tall.
			check("and a rule runs between the container's content edges",
				rects(mc("column-count:2;padding:10px"+rule, mi+mi)),
				"R6976,640,128,2560 R640,640,5760,2560 R7680,640,5760,2560")
			// --- PARAGRAPHS SPLIT ACROSS COLUMNS (D1013). A column is a
			// fragmentainer: the container's block walk runs once per column,
			// and a paragraph breaks between two lines at a column's foot as it
			// does at a page's. `mp(n)` is n lines of 20px in a 100px column
			// (each 64px word on a line of its own). orphans and widows are 2,
			// their initial values. Before this every paragraph here was ONE
			// atomic block in column one, overflowing it (six lines:
			// `G0,995 G0,2275 G0,3555 G0,4835 G0,6115 G0,7395`).
			mtx := ";font:16px A;line-height:20px"
			mp := func(n int, style string) string {
				return `<div style="` + style + `">` + strings.TrimSpace(strings.Repeat("aaaaaaaa ", n)) + `</div>`
			}
			check("a six-line paragraph in two balanced columns is three lines a column",
				paged(mc("column-count:2"+mtx, mp(6, ""))),
				"G0,995 G0,2275 G0,3555 G6400,995 G6400,2275 G6400,3555")
			// AND EACH PIECE IS ITS OWN LINES TALL: before the last column's
			// resumed paragraph took only its own lines with no room, its
			// background was the whole paragraph's 120px.
			check("and each column's piece of the paragraph is only its own lines tall",
				rects(mc("column-count:2"+mtx, mp(6, "background-color:#0000ff"))),
				"R0,0,6400,3840 R6400,0,6400,3840")
			check("and five lines balance three and two",
				paged(mc("column-count:2"+mtx, mp(5, ""))),
				"G0,995 G0,2275 G0,3555 G6400,995 G6400,2275")
			// AND `widows: 3` MOVES A LINE: three and two would leave two
			// widows, so the shortest height that fits legally is two and three.
			check("and widows: 3 moves a line into the second column",
				paged(mc("column-count:2"+mtx, mp(5, "widows:3"))),
				"G0,995 G0,2275 G6400,995 G6400,2275 G6400,3555")
			// AND THREE LINES HAVE NO LEGAL BREAK AT ALL (two and one leaves a
			// widow, one and two an orphan), so the shortest height that fits
			// legally is all three in column one.
			check("and a three-line paragraph with no legal break stays in one column",
				paged(mc("column-count:2"+mtx, mp(3, ""))),
				"G0,995 G0,2275 G0,3555")
			// AND `column-fill: auto` FILLS: 80px of column one is four lines.
			check("and column-fill: auto fills the first column with lines",
				paged(mc("column-count:2;column-fill:auto;height:80px"+mtx, mp(6, ""))),
				"G0,995 G0,2275 G0,3555 G0,4835 G6400,995 G6400,2275")
			// AND A PARAGRAPH SPANS A PAGE BREAK INSIDE COLUMNS: twelve lines,
			// five a column on page one (only the last fragment is balanced),
			// and the last two on page two stay together (one and one would be
			// an orphan and a widow).
			check("and a paragraph runs through both columns of a page and on to the next",
				paged(mc("column-count:2"+mtx, mp(12, ""))),
				"G0,995 G0,2275 G0,3555 G0,4835 G0,6115 G6400,995 G6400,2275 G6400,3555 G6400,4835 G6400,6115 | G0,995 G0,2275")
			// AND `break-inside: avoid` KEEPS IT WHOLE: after a 40px block it
			// goes to column two entire, where it would otherwise split.
			check("and break-inside: avoid on the paragraph keeps it in one column",
				paged(mc("column-count:2"+mtx, mi+mp(4, "break-inside:avoid"))),
				"F0,0 G6400,995 G6400,2275 G6400,3555 G6400,4835")
			// AND MIXED WITH AN ATOMIC BLOCK: 40px and four lines balance at
			// 80px, two lines under the block (one would be an orphan) ...
			check("and a block and a paragraph share the columns, the paragraph split",
				paged(mc("column-count:2"+mtx, mi+mp(4, ""))),
				"F0,0 G0,3555 G0,4835 G6400,995 G6400,2275")
			// ... and with `orphans: 1` one line under it is legal: 60px.
			check("and orphans: 1 lets one line stay under the block",
				paged(mc("column-count:2"+mtx, mi+mp(4, "orphans:1"))),
				"F0,0 G0,3555 G6400,995 G6400,2275 G6400,3555")
			// AND `break-before: avoid` BETWEEN TWO CHILDREN IS THE BLOCK
			// WALK'S CLASS A RETREAT: three children balance two and one
			// (`F0,0 F0,2560 F6400,0`), but the break before the third refuses,
			// so column one retreats to the first and the other two share
			// column two at the same 80px.
			check("and break-before: avoid between two children in a column is honoured",
				paged(mc("column-count:2", mi+mi+`<div style="height:40px;background-color:#00ff00;break-before:avoid;break-inside:avoid"></div>`)),
				"F0,0 F6400,0 F6400,2560")
			// AND IN AN rtl CONTAINER the first column, and the paragraph's first
			// lines, are on the right.
			check("and an rtl container's paragraph starts in the right-hand column",
				paged(`<div style="direction:rtl;width:200px;column-gap:0;column-count:2`+mtx+`">`+mp(6, "direction:ltr")+`</div>`),
				"G6400,995 G6400,2275 G6400,3555 G0,995 G0,2275 G0,3555")
			// AND A BLOCK HOLDING THE PARAGRAPH BREAKS INSIDE TOO: 10px of
			// padding above and below and four lines balance at 50px, the
			// block's background once a column, its top padding only in the
			// first (slice).
			check("and a padded block holding a paragraph breaks across the columns with it",
				paged(mc("column-count:2"+mtx, `<div style="padding:10px 0;background-color:#0000ff">`+mp(4, "")+`</div>`)),
				"F0,0 F6400,0 G0,1635 G0,2915 G6400,995 G6400,2275")
			// --- FLOATS IN COLUMNS (D1015). A column is the fragmentainer its
			// floats see: a float is placed in its column, text in the column
			// wraps it, one that does not fit the rest of a column goes to the
			// next column's top (D986, a column for a page), and a later float
			// of the context follows it there (D988). `mfl` is a 20px-wide
			// float, so a 64px word still fits beside it in a 100px column.
			// Before this a deferred float's marker never reached the next
			// column and the float was lost.
			mfl := func(w, h string) string {
				return `<div style="float:left;width:` + w + `;height:` + h + `;background-color:#00ff00"></div>`
			}
			check("a float in a column is placed there and the column's text wraps it",
				paged(mc("column-count:2"+mtx, mfl("20px", "40px")+mp(6, ""))),
				"F0,0 G1280,995 G1280,2275 G0,3555 G6400,995 G6400,2275 G6400,3555")
			check("and so is an inline float in a column's paragraph",
				paged(mc("column-count:2"+mtx, `<div><span style="float:left;width:20px;height:40px;background-color:#00ff00"></span>`+
					strings.TrimSpace(strings.Repeat("aaaaaaaa ", 6))+`</div>`)),
				"F0,0 G1280,995 G1280,2275 G0,3555 G6400,995 G6400,2275 G6400,3555")
			// AND BALANCED, a float between two paragraphs: three lines fill
			// a 60px column one, the float goes to column two's top and the
			// next paragraph's first two lines wrap it there. It was 100px
			// columns with the float under the first paragraph and the second
			// split two and ONE, a widow the balancing search had to accept
			// because the walk broke there anyway (D1017).
			check("and a float between two paragraphs in balanced columns",
				paged(mc("column-count:2"+mtx, mp(3, "")+mfl("20px", "40px")+mp(3, ""))),
				"F6400,0 G0,995 G0,2275 G0,3555 G7680,995 G7680,2275 G6400,3555")
			// A FLOAT TOO TALL FOR THE REST OF COLUMN ONE goes to column two's
			// top (60px columns; at 40px it would end at 80px), the paragraph
			// after it staying behind unnarrowed and its lines in column two
			// wrapping the float. It was lost: `G0,995 G0,2275 G0,3555 G6400,995 G6400,2275`.
			check("a float that does not fit the rest of a column moves to the next column's top",
				paged(mc("column-count:2;column-fill:auto;height:60px"+mtx, mp(2, "")+mfl("20px", "40px")+mp(3, "orphans:1"))),
				"F6400,0 G0,995 G0,2275 G0,3555 G7680,995 G7680,2275")
			// ... AN INLINE ONE TOO, anchored after the first word of a full
			// line, so at the next line's top: 60px, past the column's end.
			// It was lost too (the same text, no `F`).
			check("and so does an inline float",
				paged(mc("column-count:2;column-fill:auto;height:60px"+mtx, mp(2, "")+
					`<div style="orphans:1">aaaaaaaa <span style="float:left;width:20px;height:40px;background-color:#00ff00"></span>aaaaaaaa aaaaaaaa</div>`)),
				"F6400,0 G0,995 G0,2275 G0,3555 G7680,995 G7680,2275")
			// ... AND A LATER FLOAT FOLLOWS IT (§9.5.1 rule 6, D988), though
			// its 10px would fit at 40px: side by side at column two's top.
			// Both were lost (`G0,995 G0,2275 G0,3555`).
			check("and a later float follows a float deferred to the next column",
				paged(mc("column-count:2;column-fill:auto;height:60px"+mtx, mp(2, "")+mfl("20px", "40px")+mfl("20px", "10px")+mp(1, ""))),
				"F6400,0 F7680,0 G0,995 G0,2275 G0,3555")
			// BALANCED WITH A DEFERRED FLOAT: at 60px the 60px float goes to
			// column two's top, and the second paragraph -- one line of room
			// left in column one, which its orphans refuse -- goes after it
			// WHOLE and wraps it (D1017; it settled at 80px before, both
			// paragraphs in column one, because the walk broke the second one
			// line and one). It was lost (`G0,995 G0,2275 G0,3555 G0,4835`).
			check("and balanced columns keep a float that moves to column two",
				paged(mc("column-count:2"+mtx, mp(2, "")+mfl("20px", "60px")+mp(2, ""))),
				"F6400,0 G0,995 G0,2275 G7680,995 G7680,2275")
			// A FLOAT TALLER THAN A COLUMN stays where it is and overflows it
			// (D986's taller-than-a-page rule, a column for a page): 80px in
			// 60px columns, at 40px in column one. Only the line beside it
			// there is narrowed -- the paragraph's lines in column two lie
			// within the float's block range in the paragraph's own frame, but
			// not beside it.
			check("a float taller than a column overflows it in place, narrowing only its own column's lines",
				paged(mc("column-count:3;width:300px;column-fill:auto;height:60px"+mtx, mp(2, "")+mfl("20px", "80px")+mp(6, "orphans:1"))),
				"F0,2560 G0,995 G0,2275 G1280,3555 G6400,995 G6400,2275 G6400,3555 G12800,995 G12800,2275")
			// A FLOAT THAT DOES NOT FIT THE LAST COLUMN goes to the next page,
			// as from a page's own flow -- the control: the page's own
			// deferral already carried this one.
			check("and a float that does not fit the last column goes to the next page",
				paged(mc("column-count:2"+mtx, mp(5, "")+mp(4, "")+mfl("20px", "40px")+mp(1, ""))),
				"G0,995 G0,2275 G0,3555 G0,4835 G0,6115 G6400,995 G6400,2275 G6400,3555 G6400,4835 G6400,6115 | F0,0")
			// IN AN rtl CONTAINER column one is on the right, and a right
			// float sits at its right edge (180px), the first two lines of the
			// right-aligned paragraph 20px left of the third's.
			check("and an rtl container's float stays in the right-hand first column",
				paged(`<div style="direction:rtl;width:200px;column-gap:0;column-count:2`+mtx+`"><div style="float:right;width:20px;height:40px;background-color:#00ff00"></div>`+mp(6, "")+`</div>`),
				"F11520,0 G6960,995 G6960,2275 G8240,3555 G1840,995 G1840,2275 G1840,3555")
			// AND ON THE PAGE: a paragraph that CONTINUES on the next page
			// wraps a float deferred there (bands are read placement by
			// placement now, not at the first only). It was `F0,0 G0,995`.
			// The first three rows here, and the rtl row, passed before too.
			// `orphans: 1; widows: 1` lets it split one and one (D1017).
			check("and a paragraph continued on the next page wraps a float deferred there",
				paged(`<div style="width:100px`+mtx+`"><div style="height:40px"></div>`+mp(2, "")+mfl("20px", "40px")+mp(2, "orphans:1;widows:1")+`</div>`),
				"G0,3555 G0,4835 G0,6115 | F0,0 G1280,995")
			// --- ORPHANS AND WIDOWS WHERE THE ROOM IS SHORT (D1017). A
			// paragraph with no legal break in the room left moves WHOLE when
			// something precedes it -- the break before it is legal -- rather
			// than taking `bl-lines-take`'s last resort, which is right only
			// at a fragmentainer's top. 100px pages, 20px lines; every one of
			// these split one and one, one and two, or two and one before.
			ow := func(spacer string, n int) string {
				return `<div style="width:100px` + mtx + `"><div style="height:` + spacer + `"></div>` + mp(n, "") + `</div>`
			}
			check("a two-line paragraph with room for one line moves whole to the next page",
				paged(ow("80px", 2)), " | G0,995 G0,2275")
			check("and inside a block, the block moves whole with it",
				paged(`<div style="width:100px`+mtx+`"><div style="height:80px"></div><div>`+mp(2, "")+`</div></div>`),
				" | G0,995 G0,2275")
			check("and a three-line paragraph with room for one moves whole",
				paged(ow("80px", 3)), " | G0,995 G0,2275 G0,3555")
			check("and a three-line paragraph with room for two moves whole (two and one leaves a widow)",
				paged(ow("60px", 3)), " | G0,995 G0,2275 G0,3555")
			check("and a four-line paragraph with room for one moves whole",
				paged(ow("80px", 4)), " | G0,995 G0,2275 G0,3555 G0,4835")
			check("and a four-line paragraph with room for three splits two and two (the control)",
				paged(ow("40px", 4)), "G0,3555 G0,4835 | G0,995 G0,2275")
			check("and orphans: 1 and widows: 1 let it split one and one (the control)",
				paged(`<div style="width:100px`+mtx+`"><div style="height:80px"></div>`+mp(2, "orphans:1;widows:1")+`</div>`),
				"G0,6115 | G0,995")
			check("and a paragraph at a page's top with no legal break still breaks (the last resort)",
				paged(`<div style="width:100px`+mtx+`">`+mp(7, "orphans:6")+`</div>`),
				"G0,995 G0,2275 G0,3555 G0,4835 G0,6115 | G0,995 G0,2275")
			check("and with column-fill: auto a two-line paragraph moves whole to column two",
				paged(mc("column-count:2;column-fill:auto;height:80px"+mtx, `<div style="height:60px"></div>`+mp(2, ""))),
				"G6400,995 G6400,2275")
			check("and with column-fill: auto a three-line paragraph moves whole to column two",
				paged(mc("column-count:2;column-fill:auto;height:80px"+mtx, `<div style="height:60px"></div>`+mp(3, ""))),
				"G6400,995 G6400,2275 G6400,3555")
			check("and balanced, a paragraph after a 60px block goes whole to column two at 60px",
				paged(mc("column-count:2"+mtx, `<div style="height:60px;background-color:#00ff00;break-inside:avoid"></div>`+mp(2, ""))),
				"F0,0 G6400,995 G6400,2275")
			// --- A PARAGRAPH WHOSE DIRECTION DIFFERS FROM ITS FLOAT'S
			// CONTAINER'S (D1018). The bands' side was the float's logical
			// side in the CONTAINER's direction while their extents were
			// mirrored by the PARAGRAPH's, so an ltr paragraph in an rtl
			// container read a `float: left` as an end float at its left
			// edge and dropped below it (`F0,0 G0,3555`); the mirror case,
			// an rtl paragraph in an ltr container with `float: right`, did
			// the same (`F19200,0 G21040,3555`).
			dfl := func(dir, side, pdir string) string {
				return `<div style="` + dir + `width:400px` + mtx + `"><div style="float:` + side +
					`;width:100px;height:40px;background-color:#00ff00"></div><div style="` + pdir + `">aaaaaaaa</div></div>`
			}
			check("an ltr paragraph in an rtl container wraps a float:left beside it",
				paged(dfl("direction:rtl;", "left", "direction:ltr")), "F0,0 G6400,995")
			check("and an rtl paragraph in an ltr container wraps a float:right beside it",
				paged(dfl("", "right", "direction:rtl")), "F19200,0 G14640,995")
			check("and an rtl paragraph in an rtl container beside float:right (the control)",
				paged(dfl("direction:rtl;", "right", "")), "F19200,0 G14640,995")
			check("and an ltr paragraph in an ltr container beside float:left (the control)",
				paged(dfl("", "left", "")), "F0,0 G6400,995")
			check("and an ltr paragraph in an rtl multicol container wraps its column's float:left",
				paged(`<div style="direction:rtl;width:400px;column-count:2;column-gap:0`+mtx+`"><div style="float:left;width:100px;height:40px;background-color:#00ff00"></div><div style="direction:ltr">aaaaaaaa</div></div>`),
				"F12800,0 G19200,995")
			// --- `shape-outside` (D1031): A FLOAT'S LINES WRAP ITS SHAPE and
			// not its margin box (css-shapes-1 §3, §4). `sfl` is a 100px
			// float -- the page's whole height -- beside a 400px paragraph of
			// 20px lines, so five lines sit beside it; `xs` is each line's
			// first run's x on the first page, which is where a line's band
			// begins. Every value comes from the shape's geometry: a
			// `circle(50%)` is 50px about (50, 50), so the line [0, 20)
			// meets it at the row 30px from the centre and its edge is
			// 50 + sqrt(50^2 - 30^2) = 90px (5760); the second line's
			// nearest row is 10px off, 50 + 48.99 CEILED in LayoutUnits
			// (6336); the third holds the centre (6400, the margin box).
			sfl := func(side, shape, extra string) string {
				return `<div style="width:400px` + mtx + `"><div style="float:` + side +
					`;width:100px;height:100px;` + shape + `;` + extra + `"></div><div>` +
					strings.TrimSpace(strings.Repeat("aaaaaaaa ", 30)) + `</div></div>`
			}
			xs := func(page string) string {
				pg := strings.Split(page, " | ")[0]
				var out []string
				last := ""
				for _, op := range strings.Fields(pg) {
					if !strings.HasPrefix(op, "G") {
						continue
					}
					xy := strings.SplitN(op[1:], ",", 2)
					if xy[1] != last {
						out = append(out, xy[0])
						last = xy[1]
					}
				}
				return strings.Join(out, " ")
			}
			check("a float's margin box narrows every line beside it (the control)",
				xs(paged(sfl("left", "", ""))), "6400 6400 6400 6400 6400")
			check("shape-outside: circle(50%) narrows each line to the circle at its band",
				xs(paged(sfl("left", "shape-outside:circle(50%)", ""))),
				"5760 6336 6400 6336 5760")
			check("and shape-outside: inset(10px) starts every line 10px earlier",
				xs(paged(sfl("left", "shape-outside:inset(10px)", ""))),
				"5760 5760 5760 5760 5760")
			check("and a triangle's edge is read at each line's top",
				xs(paged(sfl("left", "shape-outside:polygon(0 0, 100% 0, 0 100%)", ""))),
				"6400 5120 3840 2560 1280")
			check("and shape-margin grows the shape: circle(40%) and 10px is circle(50%)",
				xs(paged(sfl("left", "shape-outside:circle(40%);shape-margin:10px", ""))),
				"5760 6336 6400 6336 5760")
			check("and circle(40%) alone is narrower",
				xs(paged(sfl("left", "shape-outside:circle(40%)", ""))),
				"4894 5679 5760 5679 4894")
			check("and content-box is the box inside the padding",
				xs(paged(sfl("left", "shape-outside:content-box", "width:80px;height:80px;padding:10px"))),
				"5760 5760 5760 5760 5760")
			check("and a content-box circle is of the content box",
				xs(paged(sfl("left", "shape-outside:circle(50%) content-box", "width:80px;height:80px;padding:10px"))),
				"4894 5679 5760 5679 4894")
			check("and a value it does not read wraps the margin box",
				xs(paged(sfl("left", "shape-outside:circle(10px 20px)", ""))),
				"6400 6400 6400 6400 6400")
			// A RIGHT FLOAT IS THE MIRROR: a right-aligned line ends where the
			// circle begins, 300 + 50 - 40 = 310px (19840) at the first line,
			// so its run starts there less the word's 71.25px (4560).
			check("and a right float's line ends at the circle",
				paged(`<div style="width:400px`+mtx+`"><div style="float:right;width:100px;height:100px;shape-outside:circle(50%)"></div><div style="text-align:right">aaaaaaaa</div></div>`),
				"G15280,995")
			// AND IN AN rtl CONTAINER (D1018: the sides are physical), the
			// same circle on a float:left, and on a float:right with rtl text.
			// A 100px by 40px float's `circle(50%)` is of radius half of
			// sqrt((100^2 + 40^2) / 2) -- 2437 LayoutUnits -- about (50, 20),
			// and the first line holds its centre row: 3200 + 2437.
			check("and in an rtl container a float:left's ltr lines wrap its circle",
				paged(`<div style="direction:rtl;width:400px`+mtx+`"><div style="float:left;width:100px;height:40px;shape-outside:circle(50%)"></div><div style="direction:ltr">aaaaaaaa</div></div>`),
				"G5637,995")
			check("and an rtl paragraph beside a float:right wraps its circle",
				paged(`<div style="direction:rtl;width:400px`+mtx+`"><div style="float:right;width:100px;height:100px;shape-outside:circle(50%)"></div><div>aaaaaaaa</div></div>`),
				"G15280,995")
			// AND THE REFERENCE BOX IS PHYSICAL: an rtl float's
			// `padding-left` is its inline END, and `content-box` is still the
			// box inside it -- [320px, 400px], so the rtl line ends at 320px
			// (20480 - 4560). Read as inline-start it would be [300, 380].
			check("and an rtl float's content-box keeps its padding where it is drawn",
				paged(`<div style="direction:rtl;width:400px`+mtx+`"><div style="float:right;width:80px;height:80px;padding-left:20px;shape-outside:content-box"></div><div>aaaaaaaa</div></div>`),
				"G15920,995")
			// A SHAPE THAT LEAVES NO ROOM: a 100px column beside a 100px
			// triangle has none at the top, and the line drops a strip at a
			// time until the band holds its first character (570, §9.5's
			// rule, D709) -- the strip at 9px (576), where the triangle's
			// edge is at 100 - 9px (5824).
			check("and a line the shape leaves no room for drops until it fits",
				paged(`<div style="width:100px`+mtx+`"><div style="float:left;width:100px;height:100px;shape-outside:polygon(0 0, 100% 0, 0 100%)"></div><div>aaaaaaaa</div></div>`),
				"G5824,1571")
			// --- TEXT DIRECTLY IN A MULTICOL CONTAINER (D1016) is a paragraph
			// child of it -- an anonymous block -- and breaks across the columns
			// like one. Six lines balance three a column; it was three
			// two-word lines at the full 200px, in column one
			// (`G0,995 G0,2275 G0,3555`).
			bare6 := strings.TrimSpace(strings.Repeat("aaaaaaaa ", 6))
			check("text directly in a multicol container breaks across the columns",
				paged(mc("column-count:2"+mtx, bare6)),
				"G0,995 G0,2275 G0,3555 G6400,995 G6400,2275 G6400,3555")
			// ... ITS OWN STYLE CARRIED: `widows: 3` on the container is the
			// anonymous block's (inherited, D1006), so five lines go two and
			// three.
			check("and the container's own widows apply to it",
				paged(mc("column-count:2;widows:3"+mtx, strings.TrimSpace(strings.Repeat("aaaaaaaa ", 5)))),
				"G0,995 G0,2275 G6400,995 G6400,2275 G6400,3555")
			// ... AND A FLOAT IN IT, inline, wraps it in its column.
			check("and an inline float in it is placed in its column",
				paged(mc("column-count:2"+mtx, `<span style="float:left;width:20px;height:40px;background-color:#00ff00"></span>`+bare6)),
				"F0,0 G1280,995 G1280,2275 G0,3555 G6400,995 G6400,2275 G6400,3555")
			// MIXED WITH A BLOCK CHILD: the runs either side were anonymous
			// blocks already (D1006) and split the same way -- the control.
			// Box order paints the block first. The second run's two lines
			// stay together in column two (one and one was an orphan and a
			// widow, D1017).
			check("and bare text beside a block child splits as anonymous blocks",
				paged(mc("column-count:2"+mtx, `aaaaaaaa aaaaaaaa`+mi+`aaaaaaaa aaaaaaaa`)),
				"F0,2560 G0,995 G0,2275 G6400,995 G6400,2275")
			// --- P3.1 (D1005's gap, closed here): TEXT IN AN ANONYMOUS BLOCK IS
			// LAID OUT AND DRAWN. `bt-build` wraps a run of inline siblings
			// beside a block one in an anonymous block (CSS 2.1 §9.2.1.1), and
			// the text pass's `el < 0 -> continue` drew none of it: before the
			// fix, only `<p>cd</p>` drew (`G0,995`), losing "ab" and "ef".
			// THE ORDER IS THE BOX TREE'S, NOT THE SOURCE'S: `wrap-run`'s own
			// anonymous box is `bx-add`ed AFTER the real sibling it runs
			// beside (a two-pass grouping, D228), so `cd`'s box id is lower
			// and paints first even though "ab" comes first in the markup --
			// a pre-existing property of box id order this fix does not
			// touch, not a position or content defect (every baseline below
			// is still exactly where §10.8 puts it).
			check("text in an anonymous block beside a block sibling is drawn",
				paged(`<div style="font:16px A;line-height:20px">ab<p>cd</p>ef</div>`),
				"G0,2275 G0,995 G0,3555")
			// AND BESIDE ANOTHER BLOCK, the same shape with a real block in
			// place of the paragraph -- same two lines, the control that says
			// an anonymous block behaves exactly like one its sibling already
			// is.
			check("and the same beside a block sibling that is not a paragraph",
				paged(`<div style="font:16px A;line-height:20px">ab<div>cd</div></div>`),
				"G0,2275 G0,995")
			// AND IT TAKES THE ENCLOSING ELEMENT'S `line-height` (CSS 2.1
			// §9.2.1.1: an anonymous box takes every INHERITED property from
			// its enclosing non-anonymous box) -- 40px rather than the 20px
			// above, so the anonymous line and its half-leading are taller:
			// `ab`'s baseline is 995 + 640 (half the extra 40px-20px leading)
			// = 1635, and `cd`'s line starts after it at 2560, baseline 3555.
			check("and it takes the enclosing element's line-height, not a default",
				paged(`<div style="font:16px A;line-height:40px">ab<p>cd</p></div>`),
				"G0,3555 G0,1635")
			// AND `text-align: center` ON THE PARENT APPLIES TO THE ANONYMOUS
			// LINE TOO, since `text-align` is inherited and the anonymous box
			// has no declaration of its own to override it with: "ab" and
			// "cd" are both two characters in the same font and land at the
			// same centred x, 2602.
			check("and text-align:center on the parent centres the anonymous line",
				paged(`<div style="font:16px A;line-height:20px;width:100px;text-align:center">ab<div>cd</div></div>`),
				"G2602,2275 G2602,995")
			// AND IT DOES NOT INHERIT THE PARENT'S BACKGROUND OR PADDING,
			// which are NOT inherited properties (CSS 2.1 §9.2.1.1: "the
			// non-inherited properties ... are given their initial values"):
			// ONE fill only (the div's own, `F0,0`), not a second one for the
			// anonymous block, and "ab" sits at the div's own padded content
			// edge (640, 10px) rather than 10px further in, which a second,
			// wrongly-inherited padding would have put it at.
			check("and it does not inherit the parent's background or padding",
				paged(`<div style="font:16px A;line-height:20px;width:100px;`+
					`background-color:#00ff00;padding:10px">ab<p>cd</p></div>`),
				"F0,0 G640,2915 G640,1635")
			// AND THE STRUT ITSELF IS THE ENCLOSING ELEMENT'S (§10.8.1 "the
			// strut of the parent block container element"), not nought: the
			// anonymous block's only content is a `<span>` in a SMALLER font,
			// so without the strut nothing else on the line carries the
			// div's own 40px line-height, and the line would collapse to the
			// span's own much shorter one.
			check("and the strut of an anonymous block with smaller content is the enclosing element's",
				paged(`<div style="font:16px A;line-height:40px"><span style="font:8px A">x</span><p>cd</p></div>`),
				"G0,3555 G0,1635")
			// --- P3.16 (D1007): A BLOCK CHILD IN AN RTL CONTAINER IS PLACED
			// FROM THE RIGHT. A link's inline offset was the logical one from
			// the parent's inline-START edge and every host drew it as an x
			// from the LEFT, so every child of a `direction: rtl` container
			// drew at the left. `bl-flush` now mirrors each child across its
			// parent's border box when the parent is `rtl` (`af-dir`), and
			// `bl-inline-offset` solves §10.3.3 in the CONTAINING BLOCK's
			// frame. 200px containers; a 64th of a pixel throughout.
			rb := func(style string) string {
				return `<div style="height:10px;background-color:#00ff00;` + style + `"></div>`
			}
			rtl := func(style, kids string) string {
				return `<div style="direction:rtl;width:200px` + style + `">` + kids + `</div>`
			}
			check("an rtl container places a 100px block child at its right edge",
				paged(rtl("", rb("width:100px"))), "F6400,0")
			// THE `dir` ATTRIBUTE PLACES A CHILD THE SAME WAY (D1024): a
			// `<div dir="rtl">` now computes `direction: rtl` off the UA
			// sheet's supplement, and `af-dir` reads the computed value,
			// not the literal attribute -- so this is the same placement
			// as the `style="direction:rtl"` row above, from the markup
			// HTML authors actually write.
			check("and dir=rtl on the container alone also places its child at the right",
				paged(`<div dir="rtl" style="width:200px">`+rb("width:100px")+`</div>`), "F6400,0")
			check("and an ltr container still places it at the left",
				paged(`<div style="width:200px">`+rb("width:100px")+`</div>`), "F0,0")
			check("and in an rtl container margin-right:auto puts it at the left",
				paged(rtl("", rb("width:100px;margin-right:auto"))), "F0,0")
			check("and in an rtl container margin-left:auto keeps its 20px margin-right",
				paged(rtl("", rb("width:100px;margin-left:auto;margin-right:20px"))), "F5120,0")
			// §10.3.3's OVER-CONSTRAINED CASE: "if `direction` is `rtl`,
			// `margin-left`" is the one ignored -- so 30px from the right,
			// 70px; the ltr twin keeps its 10px margin-left.
			check("and an over-constrained child of an rtl container keeps its margin-right",
				paged(rtl("", rb("width:100px;margin-left:10px;margin-right:30px"))), "F4480,0")
			check("and the ltr twin keeps its margin-left",
				paged(`<div style="width:200px">`+rb("width:100px;margin-left:10px;margin-right:30px")+`</div>`), "F640,0")
			// AN LTR CHILD OF AN RTL CONTAINER: placed by the CONTAINER's
			// direction (over-constrained, its margin-left is still the one
			// ignored), its own text by its own -- flush left inside it.
			check("and an ltr child of an rtl container is placed by the container's direction",
				paged(rtl("", rb("direction:ltr;width:100px;margin-left:10px;margin-right:30px"))), "F4480,0")
			check("and its own text runs from its own left edge",
				paged(rtl("", `<div style="direction:ltr;width:100px;font:16px A;line-height:20px">ab</div>`)),
				"G6400,995")
			// FLEX, GRID AND MULTICOL MIRROR THE SAME WAY: a row's main-start,
			// the first grid column and the first column are on the right.
			check("and an rtl flex row puts its first item at the right",
				paged(rtl(";display:flex", rb("width:50px")+rb("width:50px"))), "F9600,0 F6400,0")
			check("and an rtl grid lays its columns out right to left",
				paged(rtl(";display:grid;grid-template-columns:50px 100px", rb("")+rb(""))), "F9600,0 F3200,0")
			check("and an rtl multicol container's first column is on the right",
				paged(rtl(";column-count:2;column-gap:0", rb("")+rb(""))), "F6400,0 F0,0")
			// AND A FLOAT: `float: left` in an rtl container is its END float
			// and lands on the left; `float: right` on the right.
			check("and float:left in an rtl container is at the left",
				paged(rtl("", rb("float:left;width:50px"))), "F0,0")
			check("and float:right in an rtl container is at the right",
				paged(rtl("", rb("float:right;width:50px"))), "F9600,0")
			// AND A FLOAT'S SIDE IS PHYSICAL REGARDLESS OF ITS OWN DIRECTION
			// (P3.16, a D1007 gap): `float: left` is always physical left,
			// css-writing-modes-4 §7.5 -- "these keywords always refer to the
			// left/right side of the line, relative to the writing mode of
			// the CONTAINING BLOCK", not the float's own. A child whose own
			// `direction` is `ltr` inside an `rtl` container still floats
			// left.
			check("and float:left of an ltr-direction child in an rtl container is still at the left",
				paged(rtl("", rb("direction:ltr;float:left;width:50px"))), "F0,0")
			check("and float:right of an ltr-direction child in an rtl container is still at the right",
				paged(rtl("", rb("direction:ltr;float:right;width:50px"))), "F9600,0")
			// AND `float: inline-start` (css-logical), WHICH COMPUTES TO THE
			// KEYWORD BY THE BOX'S OWN DIRECTION (D751) -- inherited `rtl`
			// here, so it computes to `right`, the same physical side an
			// explicit `float: right` lands on.
			check("and float:inline-start in an rtl container is at the right",
				paged(rtl("", rb("float:inline-start;width:50px"))), "F9600,0")
			// --- D987: A SPLIT PARAGRAPH DRAWS ONLY ITS OWN LINES ON EACH
			// PAGE. Eight one-word lines of 20px on 100px pages: five, then
			// three. Until D987 both pages drew all eight, page two from its
			// top -- the runs are positioned in the WHOLE paragraph, and every
			// placement drew every one of them.
			w20 := `<p style="width:20px`
			words := `">aa bb cc dd ee ff gg hh</p>`
			check("a paragraph split across two pages draws each line once, on its own page",
				paged(w20+words), "G0,995 G0,2275 G0,3555 G0,4835 G0,6115 | G0,995 G0,2275 G0,3555")
			// AND THE CONTINUATION STARTS AT THE PAGE'S TOP, its top padding
			// sliced off (§4.3): 10px of padding leaves four lines on page one.
			check("and its continuation starts at the page's top, its top padding sliced off",
				paged(w20+`;padding-top:10px`+words),
				"G0,1635 G0,2915 G0,4195 G0,5475 | G0,995 G0,2275 G0,3555 G0,4835")
			// AND A DECORATION GOES WITH ITS LINE: one underline a line, five
			// and three.
			check("and an underline is drawn under its own fragment's lines only",
				paged(w20+`;text-decoration:underline`+words),
				"F0,1104 F0,2384 F0,3664 F0,4944 F0,6224 G0,995 G0,2275 G0,3555 G0,4835 G0,6115 | "+
					"F0,1104 F0,2384 F0,3664 G0,995 G0,2275 G0,3555")
			// AND SO DOES WHAT SITS ON A LINE: an inline-block and an image on
			// `gg`'s line, the seventh, are drawn once, on page two, beside it.
			// D1220: the empty inline-block sits on the third line's baseline
			// (3555, its bottom margin edge per CSS 2.1 10.8.1), 640 above it;
			// the source-less image still takes the line's own metrics.
			ib := `<span style="display:inline-block;width:10px;height:10px;background-color:#00ff00"></span>`
			check("and an inline-block on a later line is drawn on the page holding its line",
				paged(w20+`">aa bb cc dd ee ff gg `+ib+`</p>`),
				"G0,995 G0,2275 G0,3555 G0,4835 G0,6115 | G0,995 G0,2275 F0,2915")
			check("and so is an image",
				paged(w20+`">aa bb cc dd ee ff gg <img style="width:10px;height:10px;background-color:#00ff00"></p>`),
				"G0,995 G0,2275 G0,3555 G0,4835 G0,6115 | G0,995 G0,2275 F0,2628")
			// AND A LINK IS A RECTANGLE A LINE, EIGHT, and not eight on each page.
			{
				d := g.Expand(`<html><head><style>` + fontCSS +
					`body{margin:0;display:contents}` +
					`p{font:16px A;line-height:20px;width:20px;margin:0}` +
					`</style></head><body><p><a href="https://example.com/">aa bb cc dd ee ff gg hh</a></p></body></html>`)
				d.Resolve(g)
				pr := g.Project(d, nomeapi.Medium{
					Inline: 40800, FirstRoom: 6400, NextRoom: 6400,
					Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
				})
				pdf := string(readable(g.Emit(pr, d)))
				check("and a link across a split paragraph is one rectangle a line in all",
					fmt.Sprint(pr.Pages(), strings.Count(pdf, "/Subtype /Link")), "2 8")
			}
		}
	}

	// D1110: THE PAGE-MARGIN BOXES ARE DRAWN. css-page-3 5 had its cascade
	// (D712), its sizing (D314) and its counters (D717) gated and nothing drew
	// a margin box. A 400 x 300px page with 50px margins in a 32px face (one
	// font unit is one layout unit) and 40px lines: the area is 19200 x 12800
	// and a margin 3200. `mpage` lists the glyphs a page draws that are NOT
	// the body's `c` (glyph 70), as `id@x,y` in the area's coordinates with y
	// from the body's first baseline -- so a line whose top is the margin
	// box's content top at -2880 reads -2880. Glyphs: a 68, b 69, digits
	// 1-5 are 20-24, I 44, space 3, o 82, f 73; advances a 1139, b 1251,
	// digits 1139, I 569, space 569, o 1251, f 682 (hb-shape).
	{
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://example.org/m/"
		cfg.Resolver("https", func(u string) resources.Outcome {
			if strings.HasSuffix(u, "b.png") {
				return resources.Outcome{Kind: resources.Found, Bytes: tinyPNG(6, 3, 0)}
			}
			if strings.HasSuffix(u, ".png") {
				return resources.Outcome{Kind: resources.Found, Bytes: tinyPNG(4, 2, 0)}
			}
			return resources.Outcome{Kind: resources.Found, Bytes: realFont}
		})
		g := nomeapi.New(cfg)
		projectBody := func(css, body string) (*nomeapi.Document, *nomeapi.Projection) {
			d := g.Expand(`<html><head><style>` + fontCSS +
				`html{font:32px A;line-height:40px}body{margin:0}p,div{margin:0}` +
				`@page{size:400px 300px;margin:50px}` + css +
				`</style></head><body>` + body + `</body></html>`)
			d.Resolve(g)
			return d, g.Project(d, nomeapi.Medium{
				Inline: 40800, FirstRoom: 52800, NextRoom: 52800,
				Mode: wm.WmHorizontalTb(), Dir: wm.WmLtr(),
			})
		}
		project := func(css string, paras int) (*nomeapi.Document, *nomeapi.Projection) {
			return projectBody(css, strings.Repeat(`<p>c</p>`, paras))
		}
		mbody := func(css, body string, page int32) string {
			d, pr := projectBody(css, body)
			if page >= pr.Pages() {
				return "no page"
			}
			tape := port.NewCells()
			pr.DisplayList(g, d, page, tape)
			base, seen := int32(0), false
			var ops []string
			for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
				if displaylist.DlOp(tape, at) != displaylist.DlGlyphs() {
					continue
				}
				for k := int32(0); k < displaylist.DlGlyphCount(tape, at); k++ {
					id := displaylist.DlGlyphId(tape, at, k)
					y := displaylist.DlGlyphY(tape, at, k)
					if id == 70 {
						if !seen {
							base, seen = y, true
						}
						continue
					}
					ops = append(ops, fmt.Sprint(id, "@", displaylist.DlGlyphX(tape, at, k), ",", y-base))
				}
			}
			if !seen {
				return "no body"
			}
			return strings.Join(ops, " ")
		}
		mpage := func(css string, paras int, page int32) string {
			return mbody(css, strings.Repeat(`<p>c</p>`, paras), page)
		}
		// 5.2: A BOX WHOSE `content` IS NONE IS NOT GENERATED, and 5.1 makes
		// `normal` none on a margin box; a box declared with no `content`
		// at all has its initial value, `normal`.
		check("margin: a box declared without content draws nothing",
			mpage(`@page{@top-center{color:#f00}}`, 1, 0), "")
		check("margin: a box whose content is none draws nothing",
			mpage(`@page{@top-center{content:none}}`, 1, 0), "")
		check("margin: and so does one whose content is normal",
			mpage(`@page{@top-center{content:normal}}`, 1, 0), "")
		// THE TOP CENTRE, B alone on its edge: centred along the area's
		// width (5.3.2.4) -- (19200 - 2390) / 2 = 8405 -- and down its fixed
		// height, the whole top margin (5.3.3), by 6.2's `vertical-align:
		// middle`: (3200 - 2560) / 2 = 320 below the box's top at -3200.
		check("margin: @top-center is centred in the top margin",
			mpage(`@page{@top-center{content:"ab"}}`, 1, 0),
			"68@8405,-2880 69@9544,-2880")
		// A ALONE TAKES THE EDGE and is set left (6.2), C alone right.
		check("margin: @top-left is set at the area's left edge",
			mpage(`@page{@top-left{content:"ab"}}`, 1, 0),
			"68@0,-2880 69@1139,-2880")
		check("margin: @top-right is set against its right edge",
			mpage(`@page{@top-right{content:"ab"}}`, 1, 0),
			"68@16810,-2880 69@17949,-2880")
		// THE BOTTOM MARGIN starts at the area's foot, 12800, and the line
		// is centred in it the same 320 down.
		check("margin: @bottom-center sits in the bottom margin",
			mpage(`@page{@bottom-center{content:"ab"}}`, 1, 0),
			"68@8405,13120 69@9544,13120")
		// Acceptance invoice-single: font shorthand must inherit its family and
		// size through the page and through a margin context (CSS Page 3 5.1).
		check("margin: font shorthand in the page keeps generated text",
			mpage(`@page{font:32px A;@bottom-center{content:"ab"}}`, 1, 0),
			"68@8405,13120 69@9544,13120")
		check("margin: font shorthand in a margin box keeps generated text",
			mpage(`@page{@bottom-center{font:32px A;content:"ab"}}`, 1, 0),
			"68@8405,13120 69@9544,13120")
		// Liberation's hhea ascent+descent is 1854+434 font units. At
		// 32px/2048 UPEM each font unit is one LayoutUnit; removing the
		// 40px line's (2560-2288)/2=136 leading raises the body's baseline.
		check("margin: normal body line height uses measured face metrics",
			mpage(`p{line-height:normal}@page{@bottom-center{content:"ab"}}`, 1, 0),
			"68@8405,13256 69@9544,13256")
		// A SIDE BOX'S FIXED DIMENSION IS ITS WIDTH, the left margin's 3200,
		// and 6.2 centres its text in it: (3200 - 2390) / 2 = 405, so
		// -3200 + 405. Down the side it is B, centred in the area's height:
		// (12800 - 2560) / 2 = 5120.
		check("margin: @left-middle is centred in the left margin",
			mpage(`@page{@left-middle{content:"ab"}}`, 1, 0),
			"68@-2795,5120 69@-1656,5120")
		// AND @right-top IS TOP-ALIGNED (6.2), its text centred in the
		// right margin, which starts at the area's right edge, 19200.
		check("margin: @right-top is top-aligned in the right margin",
			mpage(`@page{@right-top{content:"ab"}}`, 1, 0),
			"68@19605,0 69@20744,0")
		// A CORNER IS FIXED BOTH WAYS, the two margins that meet there
		// (5.3.1), and @top-left-corner is set RIGHT (6.2): 3200 - 2390 =
		// 810 from the page's edge, -3200 + 810 in the area.
		check("margin: @top-left-corner is set right in its corner",
			mpage(`@page{@top-left-corner{content:"ab"}}`, 1, 0),
			"68@-2390,-2880 69@-1251,-2880")
		// THE AUTHOR'S OWN `vertical-align` AND `text-align` WIN OVER 6.2's.
		check("margin: an author's vertical-align bottom puts the line at the margin's foot",
			mpage(`@page{@top-center{content:"ab";vertical-align:bottom}}`, 1, 0),
			"68@8405,-2560 69@9544,-2560")
		check("margin: an author's text-align right sets @top-left right",
			mpage(`@page{@top-left{content:"ab";text-align:right}}`, 1, 0),
			"68@16810,-2880 69@17949,-2880")
		// AND PAINTED CLOCKWISE FROM THE TOP-LEFT CORNER (3.1), after the
		// page's own content -- whatever order the rules were written in.
		check("margin: the margin boxes paint in their order, after the page's content",
			mpage(`@page{@top-right{content:"a"}@top-left-corner{content:"b"}}`, 1, 0),
			"69@-1251,-2880 68@18061,-2880")
		// THE PAGE COUNTERS (6.1). Eleven one-line paragraphs, five a page,
		// make three pages; page two's `2 of 3` is 5349 wide and centred.
		pageOf := `@page{@bottom-center{content:counter(page) " of " counter(pages)}}`
		check("margin: counter(page) and counter(pages) on the second of three pages",
			mpage(pageOf, 11, 1),
			"21@6925,13120 3@8064,13120 82@8633,13120 73@9884,13120 3@10566,13120 22@11135,13120")
		check("root break: page and pages counters start at one",
			mpage(`html{break-before:page}`+pageOf, 1, 0),
			"20@6925,13120 3@8064,13120 82@8633,13120 73@9884,13120 3@10566,13120 20@11135,13120")
		check("root break: first printed page gets the first context",
			mpage(`html{break-before:page}@page:first{@top-left{content:"a"}}`, 1, 0),
			"68@0,-2880")
		check("margin: and on the last",
			mpage(pageOf, 11, 2),
			"22@6925,13120 3@8064,13120 82@8633,13120 73@9884,13120 3@10566,13120 22@11135,13120")
		check("margin: a counter's style is its own argument",
			mpage(`@page{@bottom-right{content:counter(page,upper-roman)}}`, 11, 1),
			"44@18062,13120 44@18631,13120")
		check("margin: counters() of the page counter is its one level",
			mpage(`@page{@top-left{content:counters(page,".")}}`, 11, 1),
			"21@0,-2880")
		// `counter-reset: page 4` RESETS AND THE PAGE'S OWN INCREMENT
		// FOLLOWS, so the first page is five; an increment of two makes the
		// second page four.
		check("margin: counter-reset in the page context starts the count",
			mpage(`@page{counter-reset:page 4;@top-left{content:counter(page)}}`, 1, 0),
			"24@0,-2880")
		check("margin: counter-increment in the page context steps it",
			mpage(`@page{counter-increment:page 2;@top-left{content:counter(page)}}`, 11, 1),
			"23@0,-2880")
		check("margin: counter(pages) of a one-page document is one",
			mpage(`@page{@top-left{content:counter(pages)}}`, 1, 0),
			"20@0,-2880")
		// D1111: RUNNING ELEMENTS (css-gcpm-3 1.2). `position: running(hd)`
		// takes a div out of the flow (it `does not display there`) and
		// `element(hd)` draws it in a margin box -- here `ab`, set as the
		// div's own lines are, at the top-left box's start.
		hd := `.hd{position:running(hd)}`
		cs := func(n int) string { return strings.Repeat(`<p>c</p>`, n) }
		check("running: element() draws the running element in a margin box",
			mbody(hd+`@page{@top-left{content:element(hd)}}`, `<div class="hd">ab</div>`+cs(1), 0),
			"68@0,-2880 69@1139,-2880")
		{
			_, pr := projectBody(hd, `<div class="hd">ab</div>`+cs(10))
			_, pf := projectBody(``, `<div>ab</div>`+cs(10))
			check("running: and it takes no room in the flow",
				fmt.Sprint(pr.Pages(), pf.Pages()), "2 3")
		}
		check("running: it is drawn on every page that asks",
			mbody(hd+`@page{@top-left{content:element(hd)}}`, `<div class="hd">ab</div>`+cs(10), 1),
			"68@0,-2880 69@1139,-2880")
		// css-gcpm-3 1.2.1: the copied element includes its generated content.
		check("running: before and after survive the clone",
			mbody(hd+`.hd::before{content:"a"}.hd::after{content:"b"}`+
				`@page{@top-left{content:element(hd)}}`, `<div class="hd">a</div>`+cs(1), 0),
			"68@0,-2880 68@1139,-2880 69@2278,-2880")
		// css-content-3 2.5: a 300px line is 19200 LU; b advances 1251.
		// leader(space) stretches the gap and leaves b at 19200 - 1251.
		leaderInk := func(kind, extra, title string) string {
			raw := mbody(`.lead::after{content:leader(`+kind+`) "b"}`+extra,
				`<p>c</p><p class="lead">`+title+`</p>`, 0)
			var ink []string
			for _, g := range strings.Fields(raw) {
				if !strings.HasPrefix(g, "3@") {
					ink = append(ink, g)
				}
			}
			return strings.Join(ink, " ")
		}
		check("leader: space fills the line to the end edge",
			leaderInk(`space`, ``, `a`), "68@0,2560 69@17949,2560")
		dots := func(glyph, start, advance, count int) string {
			out := []string{"68@0,2560"}
			for i := 0; i < count; i++ {
				out = append(out, fmt.Sprintf("%d@%d,2560", glyph, start+i*advance))
			}
			return strings.Join(append(out, "69@17949,2560"), " ")
		}
		check("leader: dotted uses complete copies anchored at the end",
			leaderInk(`dotted`, ``, `a`), dots(17, 1448, 569, 29))
		check("leader: a string is decoded and its line breaks ignored",
			leaderInk(`"\2e\a"`, ``, `a`), dots(17, 1448, 569, 29))
		check("leader: solid uses underscore boxes",
			leaderInk(`solid`, ``, `a`), dots(66, 2003, 1139, 14))
		check("leader: empty pattern contributes no copies",
			leaderInk(`""`, ``, `a`), "68@0,2560 69@1139,2560")
		{
			var expected []string
			for i := 0; i < 16; i++ {
				expected = append(expected, fmt.Sprintf("68@%d,2560", i*1139))
			}
			for i := 0; i < 31; i++ {
				expected = append(expected, fmt.Sprintf("17@%d,5120", 310+i*569))
			}
			expected = append(expected, "69@17949,5120")
			check("leader: one full copy requires a break before the leader",
				leaderInk(`dotted`, ``, strings.Repeat("a", 16)), strings.Join(expected, " "))
		}
        // D1165: 300px=19200 LU; a=1139,b=1251,space/dot=569.
        // a+b+a=3529, leaving15671 ->7836/7835, so b starts at8975.
        leaderSummary := func(css,body string) string {
            raw:=mbody(css,body,0);var result []string
            for _,glyph:=range strings.Fields(raw) {if !strings.HasPrefix(glyph,"3@") {result=append(result,glyph)}}
            return strings.Join(result," ")
        }
        entryCSS:=`.entry::after{content:"a" leader(space) "b" leader(space) "a"}`
        entryBody:=`<p>c</p><p class="lead"><span class="entry"></span></p>`
        check("leaders: two share one gap",leaderSummary(entryCSS,entryBody),"68@0,2560 69@8975,2560 68@18061,2560")
        check("leaders: three conserve rounded room",leaderSummary(`.entry::after{content:"a" leader(space) "b" leader(space) "a" leader(space) "b"}`,entryBody),"68@0,2560 69@5946,2560 68@12004,2560 69@17949,2560")
        {
            raw:=leaderSummary(`.entry::after{content:"a" leader(dotted) "b" leader(solid) "a"}`,entryBody)
            var labels []string;dots,solids:=0,0
            for _,glyph:=range strings.Fields(raw) {if strings.HasPrefix(glyph,"17@") {dots++} else if strings.HasPrefix(glyph,"66@") {solids++} else {labels=append(labels,glyph)}}
            check("leaders: mixed patterns keep equal room and full copies",strings.Join(labels," ")+fmt.Sprintf(" / %d,%d",dots,solids),"68@0,2560 69@8975,2560 68@18061,2560 / 13,6")
        }
        check("leaders: cannot be alone on a line",leaderSummary(`.entry::after{content:leader(dotted) leader(solid)}`,entryBody),"")
        floatCSS:=`.rail{float:left;width:100px;height:40px}`
        floatBody:=`<p>c</p><div class="rail"></div><p class="lead"><span class="entry"></span></p>`
        check("leader-bands: left float narrows a line",leaderSummary(entryCSS+floatCSS,floatBody),"68@6400,2560 69@12175,2560 68@18061,2560")
        check("leader-bands: right float narrows a line",leaderSummary(entryCSS+`.rail{float:right;width:100px;height:40px}`,floatBody),"68@0,2560 69@5775,2560 68@11661,2560")
        twoBandBody:=`<p>c</p><div class="rail"></div><p class="lead"><span class="entry"></span><br><span class="entry"></span></p>`
        check("leader-bands: a later line widens below the float",leaderSummary(entryCSS+floatCSS,twoBandBody),"68@6400,2560 69@12175,2560 68@18061,2560 68@0,5120 69@8975,5120 68@18061,5120")
        check("leader-bands: indent narrows only the first band",leaderSummary(entryCSS+floatCSS+`.lead{text-indent:10%}`,twoBandBody),"68@8320,2560 69@13135,2560 68@18061,2560 68@0,5120 69@8975,5120 68@18061,5120")
        check("leader-bands: a single leader uses its actual band",leaderSummary(floatCSS+`.lead::after{content:leader(space) "b"}`,`<p>c</p><div class="rail"></div><p class="lead">a</p>`),"68@6400,2560 69@17949,2560")

		imagesIn := func(css, body string) string {
			d, pr := projectBody(hd+`@page{@top-left{content:element(hd)}}`+css, body+cs(1))
			tape := port.NewCells()
			pr.DisplayList(g, d, 0, tape)
			var out []string
			for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
				if displaylist.DlOp(tape, at) == displaylist.DlImage() {
					out = append(out, fmt.Sprint(displaylist.DlImageId(tape, at), ":", displaylist.DlImageW(tape, at), "x", displaylist.DlImageH(tape, at)))
				}
			}
			pdf := g.Emit(pr, d)
			return strings.Join(out, " ") + fmt.Sprintf(" /objects=%d", len(imagesOf(pdf)))
		}
		check("running: an image in the subtree keeps its image and natural size",
			imagesIn(``, `<div class="hd"><img src="a.png"></div>`), "0:256x128 /objects=1")
		check("running: a generated image survives with its own id",
			imagesIn(`.hd::before{content:url(a.png)}`, `<img src="b.png"><div class="hd">a</div>`),
			"0:384x192 1:256x128 /objects=2")
		// TWO ASSIGNMENTS ON THE FIRST PAGE AND NONE ON THE SECOND: `a`
		// leads page one, `b` comes after three paragraphs, five fill it.
		two := `<div class="hd">a</div>` + cs(3) + `<div class="hd">b</div>` + cs(7)
		kw := func(k string, page int32) string {
			return mbody(hd+`@page{@top-left{content:element(hd`+k+`)}}`, two, page)
		}
		check("running: first is the page's first assignment",
			kw(``, 0), "68@0,-2880")
		check("running: last is its exit value",
			kw(`,last`, 0), "69@0,-2880")
		check("running: a page with none takes the entry value",
			kw(`,first`, 1), "69@0,-2880")
		check("running: start takes the first assignment when it leads the page",
			kw(`,start`, 0), "68@0,-2880")
		check("running: first-except is empty where it is assigned",
			kw(`,first-except`, 0), "")
		check("running: and the entry value where it is not",
			kw(`,first-except`, 1), "69@0,-2880")
		// AN ASSIGNMENT IS ON THE PAGE OF WHAT FOLLOWS IT: `b` after a full
		// first page is page two's, so page one's exit value is still `a`.
		split := `<div class="hd">a</div>` + cs(5) + `<div class="hd">b</div>` + cs(5)
		check("running: an element after a full page is assigned on the next",
			mbody(hd+`@page{@top-left{content:element(hd,last)}}`, split, 0), "68@0,-2880")
		check("running: ...and is that page's first",
			mbody(hd+`@page{@top-left{content:element(hd)}}`, split, 1), "69@0,-2880")
		check("running: start is the entry value when it does not lead",
			mbody(hd+`@page{@top-left{content:element(hd,start)}}`,
				cs(1)+`<div class="hd">a</div>`+cs(1), 0), "")
		check("running: an element nobody named draws nothing",
			mbody(hd+`@page{@top-left{content:element(other)}}`, `<div class="hd">a</div>`+cs(1), 0), "")
		// THE CLONE KEEPS ITS OWN STYLE AND INHERITS FROM WHERE IT STOOD:
		// a `font-size` on the element itself, and one on its section.
		size := func(css, body string) string {
			d, pr := projectBody(css, body)
			tape := port.NewCells()
			pr.DisplayList(g, d, 0, tape)
			for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
				if displaylist.DlOp(tape, at) == displaylist.DlGlyphs() &&
					displaylist.DlGlyphId(tape, at, 0) == 68 {
					return fmt.Sprint(displaylist.DlGlyphSize(tape, at))
				}
			}
			return "none"
		}
		check("running: the clone keeps its own font-size",
			size(`.hd{position:running(hd);font-size:16px}@page{@top-left{content:element(hd)}}`,
				`<div class="hd">a</div>`+cs(1)), "1024")
		check("running: and inherits from where it stood, not from the page",
			size(hd+`@page{font-size:8px;@top-left{content:element(hd)}}`,
				`<section style="font-size:16px"><div class="hd">a</div></section>`+cs(1)), "1024")
		// D1112: NAMED STRINGS (css-gcpm-3 1.1). `string-set` copies an
		// element's text, `as if white-space: normal had been set`, into a
		// named string that `string()` shows in a margin box.
		// ONLY THE TOP MARGIN'S GLYPHS, and a body that starts with `c`: the
		// assigning elements are drawn in the flow too.
		inTop := func(all string) string {
			var keep []string
			for _, op := range strings.Fields(all) {
				if i := strings.LastIndex(op, ","); i > 0 && strings.HasPrefix(op[i+1:], "-") {
					keep = append(keep, op)
				}
			}
			return strings.Join(keep, " ")
		}
		ss := func(set, ask, body string, page int32) string {
			return inTop(mbody(`.s{string-set:`+set+`}@page{@top-left{content:`+ask+`}}`, `<p>c</p>`+body, page))
		}
		check("string: content() is the element's text",
			ss(`hd content()`, `string(hd)`, `<div class="s">ab</div>`, 0),
			"68@0,-2880 69@1139,-2880")
		check("string: as if white-space were normal",
			ss(`hd content(text)`, `string(hd)`, "<div class=\"s\">a  \n  b</div>", 0),
			"68@0,-2880 3@1139,-2880 69@1708,-2880")
		check("string: a string before the copy",
			ss(`hd "b" content()`, `string(hd)`, `<div class="s">a</div>`, 0),
			"69@0,-2880 68@1251,-2880")
		check("string: one string-set sets two names",
			ss(`x "a", y "b"`, `string(y)`, `<div class="s">c</div>`, 0),
			"69@0,-2880")
		check("string: content(before) is the ::before's text",
			inTop(mbody(`.s{string-set:hd content(before)}.s::before{content:"b"}@page{@top-left{content:string(hd)}}`,
				`<p>c</p><div class="s">a</div>`, 0)), "69@0,-2880")
		check("string: content(after) is the ::after's, not the ::before's",
			inTop(mbody(`.s{string-set:hd content(after)}.s::before{content:"a"}.s::after{content:"b"}@page{@top-left{content:string(hd)}}`,
				`<p>c</p><div class="s">c</div>`, 0)), "69@0,-2880")
		// IN A `pre` MARGIN BOX, so the collapse is the string's and not
		// the box's own white space.
		check("string: and collapsed as content(text) is",
			inTop(mbody(`.s{string-set:hd content(before)}.s::before{content:"a  b"}@page{@top-left{content:string(hd);white-space:pre}}`,
				`<p>c</p><div class="s">c</div>`, 0)), "68@0,-2880 3@1139,-2880 69@1708,-2880")
		check("string: an element with display none still assigns",
			ss(`hd content()`, `string(hd)`, `<div class="s" style="display:none">a</div>`, 0),
			"68@0,-2880")
		sTwo := `<div class="s">a</div>` + cs(2) + `<div class="s">b</div>` + cs(7)
		check("string: last is the page's exit value",
			ss(`hd content()`, `string(hd,last)`, sTwo, 0), "69@0,-2880")
		check("string: a page with none takes the entry value",
			ss(`hd content()`, `string(hd)`, sTwo, 1), "69@0,-2880")
		check("string: first-except is empty where it is assigned",
			ss(`hd content()`, `string(hd,first-except)`, sTwo, 0), "")
		check("string: and empty before anything is assigned",
			ss(`hd content()`, `string(hd)`, cs(5)+`<div class="s">a</div>`, 0), "")
		// AND A COUNTER IN A STRING IS THE ELEMENT'S (D1116), from the same
		// resolution the generated content reads, and an `attr()` its
		// attribute.
		check("string: counter() is the element's counter",
			inTop(mbody(`.s{counter-increment:n;string-set:hd "b" counter(n)}`+
				`@page{@top-left{content:string(hd, last)}}`,
				`<p>c</p><div class="s">a</div><div class="s">a</div>`, 0)),
			"69@0,-2880 21@1251,-2880")
		check("string: and attr() its attribute",
			inTop(mbody(`.s{string-set:hd attr(title)}@page{@top-left{content:string(hd)}}`,
				`<p>c</p><div class="s" title="b">a</div>`, 0)), "69@0,-2880")
		// D1113: PAGE REFERENCES (css-content-3 2.6) -- `target-counter(url,
		// page)` written by the projection from where its target landed.
		// A link `c` on the first page and its target five lines a page
		// later; the number is drawn after the `c`.
		tc := func(ref, extra, tail string, page int32) string {
			return mbody(`.r::after{content:`+ref+`}`+extra,
				`<p><a class="r" href="#t">c</a></p>`+tail, page)
		}
		check("pageref: target-counter writes the page its target is on",
			tc(`target-counter(attr(href), page)`, ``, cs(5)+`<p id="t">c</p>`, 0), "21@1139,0")
		check("pageref: in the style it names",
			tc(`target-counter(attr(href), page, upper-roman)`, ``, cs(10)+`<p id="t">c</p>`, 0),
			"44@1139,0 44@1708,0 44@2277,0")
		check("pageref: a string URL",
			tc(`target-counter("#t", page)`, ``, cs(5)+`<p id="t">c</p>`, 0), "21@1139,0")
		check("pageref: target-counters of the page counter is its one level",
			tc(`target-counters(attr(href), page, ".")`, ``, cs(5)+`<p id="t">c</p>`, 0), "21@1139,0")
		check("pageref: and pages is the total",
			tc(`target-counter(attr(href), pages)`, ``, cs(10)+`<p id="t">c</p>`, 0), "22@1139,0")
		// `@page { counter-reset: page 4 }` MATCHES EVERY PAGE, so every
		// page resets and every page is five -- the second included.
		check("pageref: after the page context's counter-reset",
			tc(`target-counter(attr(href), page)`, `@page{counter-reset:page 4}`, cs(5)+`<p id="t">c</p>`, 0),
			"24@1139,0")
		check("pageref: and :first's reset is the first page's alone",
			tc(`target-counter(attr(href), page)`, `@page:first{counter-reset:page 4}`, cs(5)+`<p id="t">c</p>`, 0),
			"25@1139,0")
		check("pageref: an id nobody has writes nothing",
			tc(`target-counter(attr(href), page)`, ``, cs(5)+`<p id="u">c</p>`, 0), "")
		// AN IN-DOCUMENT COUNTER IS THE TARGET ELEMENT'S (D1116), css-content-3
		// 2.6 -- written once, with the generated content, because the tree
		// decides it and no page does. One nobody made is 0 (css-lists-3
		// 4.4.2); this row said nothing while only `page` was written.
		check("pageref: a counter nobody made is 0 at the target",
			tc(`target-counter(attr(href), chapter)`, ``, cs(5)+`<p id="t">c</p>`, 0), "19@1139,0")
		check("pageref: an in-document counter is the target's",
			tc(`target-counter(attr(href), n)`, `body{counter-reset:n}p{counter-increment:n}`,
				`<p>c</p><p>c</p><p id="t">c</p>`, 0), "23@1139,0")
		check("pageref: and in the style it names",
			tc(`target-counter(attr(href), n, upper-roman)`, `body{counter-reset:n}p{counter-increment:n}`,
				`<p>c</p><p>c</p><p id="t">c</p>`, 0), "44@1139,0 57@1708,0")
		check("pageref: target-counters joins the target's levels",
			tc(`target-counters(attr(href), s, "-")`, `div{counter-reset:s}div p{counter-increment:s}`,
				`<div><p>c</p><div><p>c</p><p id="t">c</p></div></div>`, 0),
			"20@1139,0 16@2278,0 21@2960,0")
		check("pageref: target-text writes the target's text",
			tc(`target-text(attr(href))`, ``, cs(5)+`<p id="t">ab</p>`, 0),
			"68@1139,0 69@2278,0")
		// THE LOOP CARRIES IT (SPEC 2.2.1): forty-four lines after a link
		// whose line holds `c` and a page number in 50px. Round 0 reads
		// `1` and fits; the target is then on page ten, `10` does not fit
		// and wraps, the line it adds moves the filler -- and the target
		// stays on page ten, so the second round's `10` is the answer.
		{
			body := `<p style="width:50px"><a class="r" href="#t">c</a></p>` + cs(44) + `<p id="t">c</p>`
			css := `.r::after{content:" " target-counter(attr(href), page)}`
			check("pageref: a number that wraps its line settles on its own page",
				mbody(css, body, 0), "20@0,2560 19@1139,2560")
			d, pr := projectBody(css, body)
			t := byID(d, "t")
			page := int32(-9)
			for b := int32(0); b < d.BoxCount(g); b++ {
				if d.BoxAt(g, b, boxtree.BfEl()) == t {
					page = pr.PageOf(b)
					break
				}
			}
			check("pageref: and the target is where the number says, the loop settled",
				fmt.Sprint(page, pr.Settled()), "9 true")
		}
		// THE MARGIN CONTEXT INHERITS FROM THE PAGE CONTEXT (4.4 and 5.1):
		// a `font-size` there reaches the glyphs, 16px.
		{
			d, pr := project(`@page{font-size:16px;@top-left{content:"a"}}`, 1)
			tape := port.NewCells()
			pr.DisplayList(g, d, 0, tape)
			size := int32(-1)
			for at := int32(0); at < port.CellsLen(tape); at = displaylist.DlNext(tape, at) {
				if displaylist.DlOp(tape, at) == displaylist.DlGlyphs() &&
					displaylist.DlGlyphId(tape, at, 0) == 68 {
					size = displaylist.DlGlyphSize(tape, at)
				}
			}
			check("margin: a margin box inherits the page context's font-size",
				fmt.Sprint(size), "1024")
		}
	}

    // D1166 CSS Masking 1 §§7.10/9: source selection, group ownership and
    // CSS luminance coefficients (2126/7152/722), never PDF RGB luminosity.
    {
        maskPDF := func(defs,body string) []byte {
            return nomeapi.New(nomeapi.NewConfig()).Render(`<style>@page{size:200px 100px;margin:0}body{margin:0}svg{display:block}</style><svg width="200" height="100"><defs>`+defs+`</defs>`+body+`</svg>`,nomeapi.Medium{Inline:12800,FirstRoom:6400,NextRoom:6400})
        }
        shape:=`<rect x="10" y="20" width="80" height="40" fill="blue" mask="url(#m)"/>`
        for _,tc:=range []struct{name,attrs,paint,kind string}{
            {"default luminance","",`fill="red"`,"Luminosity"},
            {"alpha ignores black",`mask-type="alpha"`,`fill="black"`,"Alpha"},
            {"CSS alpha wins presentation",`mask-type="luminance" style="mask-type:alpha"`,`fill="red"`,"Alpha"},
            {"object content units",`maskContentUnits="objectBoundingBox"`,`fill="white"`,"Luminosity"},
            {"user region units",`maskUnits="userSpaceOnUse" x="0" y="0" width="120" height="80"`,`fill="white"`,"Luminosity"},
        } {
            pdf:=maskPDF(`<mask id="m" `+tc.attrs+`><rect width="100%" height="100%" `+tc.paint+`/></mask>`,shape)
            check("svg-mask: "+tc.name,fmt.Sprint(bytes.Contains(pdf,[]byte("/S /"+tc.kind))),"true")
            check("svg-mask: vector "+tc.name,fmt.Sprint(len(imagesOf(pdf))),"0")
        }
        defs:=`<mask id="m" mask-type="alpha"><rect width="200" height="100"/></mask><clipPath id="c"><rect width="100" height="80"/></clipPath>`
        pdf:=maskPDF(defs,`<g opacity=".5" clip-path="url(#c)">`+shape+`</g>`)
        check("svg-mask: mask nests inside clip and opacity",fmt.Sprint(bytes.Count(pdf,[]byte("/SMask"))),"2")
        plain:=maskPDF(`<mask id="m"><rect width="200" height="100" fill="lime"/></mask>`,shape)
        check("svg-mask: CSS green becomes gray 182 of 255",fmt.Sprint(bytes.Contains(readable(plain),[]byte("0.7109375 0.7109375 0.7109375 rg"))),"true")
        degenerate:=maskPDF(`<mask id="m"><rect width="200" height="100" fill="black"/></mask>`,`<line x1="10" y1="50" x2="190" y2="50" stroke="blue" stroke-width="10" mask="url(#m)"/>`)
        // SVG2 8.11: objectBoundingBox effects are ignored for zero geometry
        // dimensions, including stroked horizontal/vertical lines.
        check("svg-mask: degenerate object bounds ignore the mask effect",fmt.Sprint(bytes.Contains(degenerate,[]byte("/S /Luminosity"))),"false")
        override:=maskPDF(`<mask id="m" mask-type="alpha"><rect width="200" height="100" fill="red"/></mask>`,strings.Replace(shape,`mask=`,`style="mask-mode:luminance" mask=`,1))
        check("svg-mask: mask-mode overrides source type",fmt.Sprint(bytes.Contains(override,[]byte("/S /Luminosity"))),"true")
        rootMask:=nomeapi.New(nomeapi.NewConfig()).Render(`<style>@page{size:200px 100px;margin:0}body{margin:0}svg{display:block}</style><svg width="200" height="100" mask="url(#m)"><defs><mask id="m"><rect width="200" height="100" fill="white"/></mask></defs><rect width="200" height="100" fill="blue"/></svg>`,nomeapi.Medium{Inline:12800,FirstRoom:6400,NextRoom:6400})
        check("svg-mask: root masks its complete vector occurrence",fmt.Sprint(bytes.Contains(readable(rootMask),[]byte("0.99609375 0.99609375 0.99609375 rg"))&&bytes.Contains(rootMask,[]byte("/S /Luminosity"))),"true")
        group:=maskPDF(`<mask id="m" maskContentUnits="objectBoundingBox"><rect width="1" height="1" fill="white"/></mask>`,`<g mask="url(#m)"><rect x="10" y="20" width="80" height="40" fill="blue"/></g>`)
        check("svg-mask: container object bounds retain mask paint",fmt.Sprint(bytes.Contains(readable(group),[]byte("0.99609375 0.99609375 0.99609375 rg"))),"true")
        for _,name:=range []string{"logo.png","webp/lossless.webp"}{
            cfg:=nomeapi.NewConfig();cfg.BaseURL="https://mask.test/"
            cfg.Resolver("https",func(u string)resources.Outcome{
                data,err:=os.ReadFile(filepath.Join(os.Args[1],"..","acceptance","assets",strings.TrimPrefix(u,cfg.BaseURL)));if err!=nil{return resources.Outcome{Kind:resources.Absent}};return resources.Outcome{Kind:resources.Found,Bytes:data}
            })
            raster:=nomeapi.New(cfg).Render(`<style>@page{size:200px 100px;margin:0}body{margin:0}svg{display:block}</style><svg width="200" height="100"><defs><mask id="m"><image href="`+name+`" width="200" height="100"/></mask></defs><rect width="200" height="100" fill="blue" mask="url(#m)"/></svg>`,nomeapi.Medium{Inline:12800,FirstRoom:6400,NextRoom:6400})
            gray:=true;found:=false
            for _,im:=range imagesOf(raster){if strings.Contains(im.dict,"/DeviceRGB"){found=true;for px:=0;px+2<len(im.plain);px+=3{if im.plain[px]!=im.plain[px+1]||im.plain[px]!=im.plain[px+2]{gray=false}}}}
            check("svg-mask: luminance raster gray planes "+name,fmt.Sprint(found&&gray),"true")
        }

    }

	// D1148 production SVG assertions, independent of the XML/path laws.
	{
		cfg := nomeapi.NewConfig()
		cfg.BaseURL = "https://svg.example/assets/"
		calls := 0
		assets := map[string]string{
			"logo.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40" viewBox="0 0 80 40"><path fill="#125dcc" d="M0 0H80V40H0Z"/><circle cx="20" cy="20" r="10" fill="white"/></svg>`,
			"ratio.svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 1"><path d="M0 0H2V1H0Z"/></svg>`,
			"width.svg": `<svg xmlns="http://www.w3.org/2000/svg" width="80"><rect width="100%" height="100%"/></svg>`,
			"height.svg": `<svg xmlns="http://www.w3.org/2000/svg" height="40"><rect width="100%" height="100%"/></svg>`,
			"bare.svg": `<svg xmlns="http://www.w3.org/2000/svg"><rect width="100%" height="100%"/></svg>`,
			"a.ttf": string(realFont),
            "bad.svg": `<svg xmlns="http://www.w3.org/2000/svg"><g></svg>`,
		}
		cfg.Resolver("https", func(u string) resources.Outcome {
			calls++
			v, found := assets[strings.TrimPrefix(u, cfg.BaseURL)]
			if found { return resources.Outcome{Kind:resources.Found,Bytes:[]byte(v)} }
			return resources.Outcome{Kind:resources.Absent}
		})
		svgEngine := nomeapi.New(cfg)
		for _, tc := range []struct{url,want string}{
			{"logo.svg","80 40 true"}, {"ratio.svg","-1 -1 true"},
			{"width.svg","80 -1 true"}, {"height.svg","-1 40 true"},
			{"bare.svg","-1 -1 true"}, {"bad.svg","0 0 false"},
		} {
			doc := svgEngine.Expand(`<img id=t src="`+tc.url+`">`); doc.Resolve(svgEngine)
			w,h,ok := doc.ImageOf(byID(doc,"t"))
			check("svg: independent intrinsic metadata "+tc.url,fmt.Sprintf("%d %d %v",w,h,ok),tc.want)
		}
		markup := `<style>@page{size:300px 200px;margin:0}body{margin:0;color:red}img{display:block;width:80px;height:40px}</style><img src=logo.svg><img src=logo.svg>`
		calls=0
		doc := svgEngine.Expand(markup); doc.Resolve(svgEngine)
		pdf := svgEngine.Emit(svgEngine.Project(doc,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64}),doc)
		plain := readable(pdf)
		check("svg: repeated logo is one fetch",fmt.Sprint(calls),"1")
		check("svg: native PDF contains curves",fmt.Sprint(bytes.Contains(plain,[]byte(" c\n"))),"true")
        check("svg: Form stream dictionary separates PDF names from numbers",fmt.Sprint(regexp.MustCompile(`/Length[0-9]`).Match(pdf)),"false")
		check("svg: no raster image XObject",fmt.Sprint(len(imagesOf(pdf))),"0")
		check("svg: equivalent logo variants share one Form",fmt.Sprint(bytes.Count(pdf,[]byte("/Subtype /Form"))),"1")
		check("svg: each occurrence invokes the Form",fmt.Sprint(bytes.Count(plain,[]byte(" Do\n"))),"2")
        back, svgErr := nomeapi.Unmarshal(doc.Marshal())
        check("svg: parsed assets survive a bundle round trip",fmt.Sprint(svgErr==nil),"true")
        if svgErr==nil {
            check("svg: bundle round trip retains encoded parsed assets",fmt.Sprint(back.Marshal()==doc.Marshal()),"true")
        }

        positioned := svgEngine.Render(`<style>`+fontCSS+`body{font:16px A}@page{size:300px 200px;margin:0}body{margin:0}.graphic{position:absolute;left:20px;top:30px;width:80px;height:40px}</style><div class=graphic><img width=80 height=40 src=logo.svg></div>`,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64})
        check("svg: an inline logo inside a positioned container has a placement",fmt.Sprint(bytes.Count(positioned,[]byte("/Subtype /Form"))),"1")

		for _,tc := range []struct{url,css,want string}{
			{"ratio.svg","width:80px;height:auto","5120 2560"},
            {"ratio.svg","width:50%;height:auto","12800 6400"},
			{"width.svg","width:auto;height:auto","5120 9600"},
			{"height.svg","width:auto;height:auto","19200 2560"},
			{"bare.svg","width:auto;height:auto","19200 9600"},
		} {
			doc := svgEngine.Expand(`<style>body{margin:0}img{display:block;`+tc.css+`}</style><img src="`+tc.url+`">`);doc.Resolve(svgEngine)
			pr:=svgEngine.Project(doc,nomeapi.Medium{Inline:400*64,FirstRoom:300*64,NextRoom:300*64});tape:=port.NewCells();pr.DisplayList(svgEngine,doc,0,tape)
			got:="none"
			for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at){if displaylist.DlOp(tape,at)==displaylist.DlImage(){got=fmt.Sprint(displaylist.DlImageW(tape,at)," ",displaylist.DlImageH(tape,at));break}}
			check("svg: replaced sizing "+tc.url,got,tc.want)
		}
	}

	// D1149: inline instances resolve their source graph before projection.
	{
		cfg:=nomeapi.NewConfig();cfg.BaseURL="https://svg.test/invoice/"
		calls:=map[string]int{}
        pendingSVG:=false
		assets:=map[string]string{
			"assets/sprite.svg":`<svg xmlns="http://www.w3.org/2000/svg"><defs><symbol id="p" viewBox="0 0 10 10"><path fill="currentColor" d="M0 0H10V10H0Z"/></symbol></defs></svg>`,
			"assets/nested/deep.svg":`<svg xmlns="http://www.w3.org/2000/svg"><g id="relay"><use href="../sprite.svg#p" width="100" height="100"/></g></svg>`,
			"assets/private.svg":`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><defs><rect id="r" width="10" height="10"/></defs><use href="#r"/><use href="sprite.svg#p"/></svg>`,
		}
		cfg.Resolver("https",func(u string)resources.Outcome{
			key:=strings.TrimPrefix(u,cfg.BaseURL);calls[key]++
            if pendingSVG && key=="assets/sprite.svg" {return resources.Outcome{Kind:resources.Deferred}}
			if b,ok:=assets[key];ok{return resources.Outcome{Kind:resources.Found,Bytes:[]byte(b)}}
			return resources.Outcome{Kind:resources.Absent}
		})
		eng:=nomeapi.New(cfg);medium:=nomeapi.Medium{Inline:400*64,FirstRoom:200*64,NextRoom:200*64}
		frame:=`<style>body{margin:0}svg,img{display:block}@page{size:400px 200px;margin:0}</style>`
		markup:=frame+`<svg id="s" xmlns:xlink="http://www.w3.org/1999/xlink" width="300" height="120" viewBox="0 0 300 120" color="blue"><use href="assets/sprite.svg#p" width="90" height="100"/><use xlink:href="assets/sprite.svg#p" x="100" width="90" height="100"/><use href="assets/sprite.svg#p" x="200" width="90" height="100"/></svg>`
		doc:=eng.Expand(markup);doc.Resolve(eng)
		w,h,ok:=doc.ImageOf(byID(doc,"s"));check("svg3: inline root has intrinsic metadata",fmt.Sprintf("%d %d %v",w,h,ok),"300 120 true")
		check("svg3: one canonical external fetch without fragments",fmt.Sprint(calls),"map[assets/sprite.svg:1]")
		beforeProjection:=fmt.Sprint(calls)
        pdf:=eng.Emit(eng.Project(doc,medium),doc);plain:=readable(pdf)
        check("svg3: projection and emission perform no resource fetch",fmt.Sprint(fmt.Sprint(calls)==beforeProjection),"true")
		check("svg3: one outer Form and one equivalent symbol Form",fmt.Sprint(bytes.Count(pdf,[]byte("/Subtype /Form"))),"2")
		check("svg3: outer occurrence plus three symbol invocations",fmt.Sprint(bytes.Count(plain,[]byte(" Do\n"))),"4")
		check("svg3: instances remain vector",fmt.Sprint(len(imagesOf(pdf))),"0")
		warm:=eng.Render(markup,medium);check("svg3: a warm engine produces identical document-local resources",fmt.Sprint(bytes.Equal(pdf,warm)),"true")
		// Existing PDF RGB channels are Q8: channel 255 is 255/256.
		red:=eng.Render(strings.Replace(markup,`color="blue"`,`color="red"`,1),medium)
		check("svg3: inherited context paint changes the symbol variant",fmt.Sprint(bytes.Contains(readable(red),[]byte("0.99609375 0 0 rg"))),"true")
		check("svg3: reordered documents cannot poison parsed sources",fmt.Sprint(bytes.Equal(pdf,eng.Render(markup,medium))),"true")

        saved:=assets["assets/sprite.svg"]
        assets["assets/sprite.svg"]=strings.Replace(saved,"currentColor","yellow",1)
        revised:=eng.Render(markup,medium)
        check("svg3: changed bytes invalidate a cached resource version",fmt.Sprint(bytes.Contains(readable(revised),[]byte("0.99609375 0.99609375 0 rg"))),"true")
        assets["assets/sprite.svg"]=saved
        check("svg3: an earlier version remains an immutable cache entry",fmt.Sprint(bytes.Equal(pdf,eng.Render(markup,medium))),"true")
        pendingSVG=true
        suspended:=eng.Expand(markup);suspended.Resolve(eng)
        check("svg3: deferred external use remains retryable",fmt.Sprint(suspended.Deferred()),"1")
        pendingSVG=false;suspended.Resolve(eng)
        check("svg3: completed closure clears deferral",fmt.Sprint(suspended.Deferred()),"0")
        retried:=eng.Emit(eng.Project(suspended,medium),suspended)
        check("svg3: retry closes the same immutable graph",fmt.Sprint(bytes.Equal(pdf,retried)),"true")

		local:=eng.Render(frame+`<svg width="200" height="100"><defs fill="green"><symbol id="p" viewBox="0 0 10 10"><rect width="10" height="10"/></symbol></defs><use href="#p" width="100" height="100" fill="red"/><use href="#p" x="100" width="100" height="100" fill="blue"/></svg>`,medium)
		check("svg3: different inherited paints need separate symbol Forms",fmt.Sprint(bytes.Count(local,[]byte("/Subtype /Form"))),"3")
		lp:=readable(local)
		check("svg3: instances inherit use paint rather than defs ancestors",fmt.Sprint(bytes.Contains(lp,[]byte("0.99609375 0 0 rg"))&&bytes.Contains(lp,[]byte("0 0 0.99609375 rg"))),"true")
		cycle:=eng.Render(frame+`<svg width="100" height="100"><defs><g id="a"><use href="#b"/><rect width="10" height="10"/></g><g id="b"><use href="#a"/></g></defs><use href="#a"/></svg>`,medium)
		check("svg3: cyclic branches terminate and preserve valid siblings",fmt.Sprint(bytes.Count(readable(cycle),[]byte("\nf\n"))),"1")
		ancestor:=eng.Render(frame+`<svg width="100" height="100"><g id="a"><rect width="10" height="10"/><use href="#a"/></g></svg>`,medium)
		check("svg3: an ancestor reference paints no duplicate prefix",fmt.Sprint(bytes.Count(readable(ancestor),[]byte("\nf\n"))),"1")
		calls=map[string]int{}
		private:=eng.Render(frame+`<img src="assets/private.svg">`,medium)
		check("svg3: SVG-as-image cannot fetch external use sources",fmt.Sprint(calls),"map[assets/private.svg:1]")
		check("svg3: local image references remain usable in secure static mode",fmt.Sprint(bytes.Count(readable(private),[]byte("\nf\n"))),"1")

        calls=map[string]int{}
        mixed:=eng.Render(frame+`<img src="assets/private.svg"><svg width="100" height="100" color="blue"><use href="assets/private.svg"/></svg>`,medium)
        check("svg3: one URL can serve image and external use processing modes",fmt.Sprint(calls),"map[assets/private.svg:1 assets/sprite.svg:1]")
        check("svg3: instance loading cannot broaden image processing mode",fmt.Sprint(bytes.Count(readable(mixed),[]byte("\nf\n"))),"3")
        assets["assets/clone.svg"]=assets["assets/private.svg"]
        aliases:=eng.Render(frame+`<img src="assets/private.svg"><img src="assets/clone.svg">`,medium)
        check("svg3: equivalent closed image variants share a Form across aliases",fmt.Sprint(bytes.Count(aliases,[]byte("/Subtype /Form"))),"1")

		calls=map[string]int{}
		deep:=eng.Render(frame+`<svg width="100" height="100"><use href="assets/nested/deep.svg#relay"/></svg>`,medium)
		check("svg3: external closure uses the originating asset base",fmt.Sprint(calls),"map[assets/nested/deep.svg:1 assets/sprite.svg:1]")
		check("svg3: external references are closed before painting",fmt.Sprint(bytes.Count(deep,[]byte("/Subtype /Form"))),"2")
	}

    // SVG2 styling/geometry and Selectors4 namespace rules. These are
    // production assertions: ordinary document cascade through vector paint.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://svg4.test/"
        cfg.Resolver("https",func(u string) resources.Outcome {
            if strings.HasSuffix(u,"theme.css") {return resources.Outcome{Kind:resources.Found,Bytes:[]byte(`@namespace s "http://www.w3.org/2000/svg"; body .sheet s|rect{fill:#00ff00}`)}};return resources.Outcome{Kind:resources.Absent}
        })
        eng:=nomeapi.New(cfg);medium:=nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64}
        frame:=`<style>body{margin:0}svg{display:block}@page{size:300px 200px;margin:0}</style>`
        for _,tc:=range []struct{name,css,markup,colour string}{
            {"HTML ancestry","body .icon rect{fill:#ff0000}",`<svg class=icon width=80 height=40><rect width=80 height=40 fill=blue /></svg>`,"0.99609375 0 0 rg"},
            {"inheritance from HTML","body{fill:#00ff00}",`<svg width=80 height=40><rect width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
            {"presentation beats inheritance","body{fill:red}",`<svg width=80 height=40 fill=blue><rect width=80 height=40 /></svg>`,"0 0 0.99609375 rg"},
            {"custom properties","body{--paint:#00ff00} svg rect{fill:var(--paint)}",`<svg width=80 height=40><rect width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
            {"layer beats presentation","@layer a{rect{fill:#00ff00}}",`<svg width=80 height=40><rect width=80 height=40 fill=red /></svg>`,"0 0.99609375 0 rg"},
            {"invalid computed paint unsets","body{fill:#00ff00} rect{fill:var(--missing)}",`<svg width=80 height=40><rect width=80 height=40 fill=red /></svg>`,"0 0.99609375 0 rg"},
            {"stroke is a paint longhand","rect{fill:none;stroke:blue;stroke-width:2}",`<svg width=80 height=40><rect x=1 y=1 width=78 height=38 /></svg>`,"0 0 0.99609375 RG"},
            {"inline important","rect{fill:red!important}",`<svg width=80 height=40><rect style="fill:#00ff00!important" width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
            {"namespace URI aliases",`@namespace s "http://www.w3.org/2000/svg"; s|rect{fill:#00ff00}`,`<svg width=80 height=40><rect width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
            {"default namespace",`@namespace "http://www.w3.org/1999/xhtml"; rect{fill:red} *|rect{stroke:blue}`,`<svg width=80 height=40><rect width=80 height=40 fill="#00ff00" /></svg>`,"0 0.99609375 0 rg"},
            {"foreign type cache preserves case","linearGradient{fill:red} lineargradient{fill:blue} rect{fill:#00ff00} RECT{fill:red}",`<svg width=80 height=40><rect width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
            {"foreign attribute case","[viewbox]{fill:red}[viewBox]{fill:#00ff00}",`<svg width=80 height=40 viewBox="0 0 80 40"><rect width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
            {"attribute namespace",`@namespace x "http://www.w3.org/1999/xlink"; [href]{fill:red}[x|href]{fill:#00ff00}`,`<svg width=80 height=40><rect xlink:href="#r" width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
            {"any attribute namespace",`[*|href]{fill:#00ff00}`,`<svg width=80 height=40><rect xlink:href="#r" width=80 height=40 /></svg>`,"0 0.99609375 0 rg"},
        } {
            pdf:=eng.Render(frame+`<style>`+tc.css+`</style>`+tc.markup,medium)
            check("svg4: "+tc.name,fmt.Sprint(bytes.Contains(readable(pdf),[]byte(tc.colour))),"true")
        }
        overflow:=eng.Render(frame+`<svg width=80 height=40 style="overflow:visible"><rect x=-10 y=-10 width=100 height=60 fill=blue /></svg>`,medium)
        // Conservative path bounds add one path unit, then outward-round to LU.
        bounds:=regexp.MustCompile(`/BBox\s*\[([^]]+)\]`).FindAllSubmatch(readable(overflow),-1)
        expandedBounds:=false
        for _,b:=range bounds {if strings.Join(strings.Fields(string(b[1]))," ")=="-7.51171875 -7.51171875 67.51171875 37.51171875" {expandedBounds=true}}
        check("svg4: inline overflow keeps its conservative Form bounds",fmt.Sprint(expandedBounds),"true")
        linked:=eng.Render(frame+`<link rel=stylesheet href=theme.css><svg class=sheet width=80 height=40><rect width=80 height=40 /></svg>`,medium)
        check("svg4: linked author sheet",fmt.Sprint(bytes.Contains(readable(linked),[]byte("0 0.99609375 0 rg"))),"true")
        d:=eng.Expand(frame+`<style>svg{width:120px;height:auto}rect{width:100%;height:100%;fill:blue}</style><svg id=t width=80 height=40 viewBox="0 0 2 1"><rect id="shape4" /></svg>`);d.Resolve(eng)
        pr:=eng.Project(d,medium);tp:=port.NewCells();pr.DisplayList(eng,d,0,tp)
        dimensions:="";for i:=int32(0);i<port.CellsLen(tp);i=displaylist.DlNext(tp,i){if displaylist.DlOp(tp,i)==displaylist.DlImage(){dimensions=fmt.Sprintf("%d %d",displaylist.DlImageW(tp,i),displaylist.DlImageH(tp,i))}}
        check("svg4: CSS width with viewBox auto height",dimensions,"7680 3840")
        check("svg4: CSS geometry declaration", d.Value(byID(d,"shape4"),"width")+" "+d.Value(byID(d,"shape4"),"height")+" "+d.Value(byID(d,"shape4"),"fill"),"100% 100% blue")
        check("svg4: CSS geometry reaches paint",fmt.Sprint(bytes.Contains(readable(eng.Emit(pr,d)),[]byte("0 0 0.99609375 rg"))),"true")
    }

    // SVG Slice 5: every consumer uses the same resolved vector asset contract.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://svg5.test/"
        png:=buildPNG(2,1,2,false,nil,nil,func(x,y,c int)byte {if c==x {return 255};return 0})
        jpeg,err:=os.ReadFile(filepath.Join(os.Args[1],"..","acceptance","assets","logo.jpg"));if err!=nil {panic(err)}
        assets:=map[string][]byte{
            "logo.svg":[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="blue" /></svg>`),
            "ratio.svg":[]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 1"><rect width="2" height="1" fill="blue" /></svg>`),
            "bare.svg":[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect width="100%" height="100%" fill="blue" /></svg>`),
            "nested.svg":[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="80" height="40" fill="blue" /><image href="logo.svg" width="80" height="40" /></svg>`),
            "local.svg":[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><defs><symbol id="r" viewBox="0 0 2 1"><rect width="2" height="1" fill="blue" /></symbol></defs><use href="#r" width="80" height="40" /></svg>`),
            "r.png":png,"r.jpg":jpeg,"a.ttf":realFont,
        }
        calls:=map[string]int{}
        cfg.Resolver("https",func(u string) resources.Outcome {
            key:=u[strings.LastIndex(u,"/")+1:];calls[key]++
            if b,ok:=assets[key];ok {return resources.Outcome{Kind:resources.Found,Bytes:b}}
            return resources.Outcome{Kind:resources.Absent}
        })
        eng:=nomeapi.New(cfg);medium:=nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64}
        frame:=`<style>`+fontCSS+`@page{size:300px 200px;margin:0}body{margin:0;font:16px A}</style>`
        countForms:=func(pdf []byte)int{return bytes.Count(pdf,[]byte("/Subtype /Form"))}
        background:=eng.Render(frame+`<div style="width:160px;height:80px;background:url(logo.svg) repeat"></div>`,medium)
        check("svg5: background-only SVG is a Form",fmt.Sprint(countForms(background)),"1")
        check("svg5: repeated background keeps a PDF tiling pattern",fmt.Sprint(bytes.Contains(background,[]byte("/PatternType 1"))),"true")
        check("svg5: vector background has no Image XObjects",fmt.Sprint(len(imagesOf(background))),"0")
        twin:=eng.Render(frame+`<div style="width:160px;height:80px;background:url(logo.svg)"></div><div style="width:160px;height:80px;background:url(logo.svg)"></div>`,medium)
        check("svg5: equivalent background sizes reuse a Form",fmt.Sprint(countForms(twin)),"1")
        for _,tc:=range []struct{source,size string;w,h int32}{
            {"ratio.svg","auto",6400,3200}, // 100x50 default object size constrained by its 2:1 ratio.
            {"ratio.svg","50px auto",3200,1600},
            {"bare.svg","auto",6400,3200},
        }{
            d:=eng.Expand(frame+`<div style="width:100px;height:50px;background:url(`+tc.source+`) 0 0/`+tc.size+` no-repeat"></div>`);d.Resolve(eng);pr:=eng.Project(d,medium)
            tape:=port.NewCells();pr.DisplayList(eng,d,0,tape);dims:=""
            for i:=int32(0);i<port.CellsLen(tape);i=displaylist.DlNext(tape,i){if displaylist.DlOp(tape,i)==displaylist.DlTile(){dims=fmt.Sprintf("%d %d",displaylist.DlTileTw(tape,i),displaylist.DlTileTh(tape,i))}}
            check("svg5: independent background intrinsics "+tc.source+" "+tc.size,dims,fmt.Sprintf("%d %d",tc.w,tc.h))
            check("svg5: ratio/bare background paint "+tc.source+" "+tc.size,fmt.Sprint(countForms(eng.Emit(pr,d))),"1")
        }
        for _,tc:=range []struct{name,html string}{
            {"list image",`<ul style="list-style-image:url(logo.svg)"><li>parcel</li></ul>`},
            {"generated url",`<style>p::before{content:url(logo.svg)}</style><p>parcel</p>`},
        }{pdf:=eng.Render(frame+tc.html,medium);check("svg5: "+tc.name+" is vector",fmt.Sprint(countForms(pdf)),"1");check("svg5: "+tc.name+" has no raster",fmt.Sprint(len(imagesOf(pdf))),"0")}
        for _,tc:=range []struct{fit string;x,y,w,h int32}{
            {"contain",0,3200,6400,3200},{"cover",-6400,0,12800,6400},{"none",1280,3840,5120,2560},
        }{
            d:=eng.Expand(frame+`<img src=logo.svg style="display:block;width:100px;height:100px;object-fit:`+tc.fit+`;object-position:right bottom">`);d.Resolve(eng);pr:=eng.Project(d,medium);tape:=port.NewCells();pr.DisplayList(eng,d,0,tape);dims:=""
            for i:=int32(0);i<port.CellsLen(tape);i=displaylist.DlNext(tape,i){if displaylist.DlOp(tape,i)==displaylist.DlImage(){dims=fmt.Sprintf("%d %d %d %d",displaylist.DlImageX(tape,i),displaylist.DlImageY(tape,i),displaylist.DlImageW(tape,i),displaylist.DlImageH(tape,i))}}
            check("svg5: object-fit and bottom-right position "+tc.fit,dims,fmt.Sprintf("%d %d %d %d",tc.x,tc.y,tc.w,tc.h))
        }
        inline:=func(children string)string{return frame+`<svg width=160 height=80>`+children+`</svg>`}
        calls=map[string]int{}
        vector:=eng.Render(inline(`<image href=logo.svg width=80 height=40 /><image href=logo.svg x=80 y=40 width=80 height=40 />`),medium)
        check("svg5: repeated nested SVG is outer plus shared child Form",fmt.Sprint(countForms(vector)),"2")
        check("svg5: nested SVG stays vector",fmt.Sprint(len(imagesOf(vector))),"0")
        check("svg5: nested SVG is resolved once",fmt.Sprint(calls["logo.svg"]),"1")
        for _,tc:=range []struct{name,url string}{{"PNG","r.png"},{"JPEG","r.jpg"}}{
            pdf:=eng.Render(inline(`<image href="`+tc.url+`" width=80 height=40 /><image href="`+tc.url+`" x=80 width=80 height=40 />`),medium)
            check("svg5: nested "+tc.name+" has one shared image XObject",fmt.Sprint(len(imagesOf(pdf))),"1")
            check("svg5: nested "+tc.name+" retains vector parent",fmt.Sprint(countForms(pdf)),"1")
        }
        precedence:=eng.Render(inline(`<image href=logo.svg xlink:href=missing.svg width=80 height=40 />`),medium)
        check("svg5: image href precedes xlink href",fmt.Sprint(countForms(precedence)),"2")
        fallback:=eng.Render(inline(`<image href=missing.svg width=80 height=40 /><image href=logo.svg x=80 width=80 height=40 />`),medium)
        check("svg5: missing image does not suppress its sibling",fmt.Sprint(countForms(fallback)),"2")
        calls=map[string]int{}
        static:=eng.Render(frame+`<img src=nested.svg>`,medium)
        check("svg5: external SVG image refuses external child fetch",fmt.Sprint(calls["logo.svg"]),"0")
        check("svg5: secure-static source keeps its own vector shapes",fmt.Sprint(countForms(static)),"1")
        dataSVG:=`data:image/svg+xml,%3Csvg xmlns=%22http://www.w3.org/2000/svg%22 width=%2280%22 height=%2240%22%3E%3Crect width=%2280%22 height=%2240%22 fill=%22blue%22/%3E%3C/svg%3E`
        assets["data.svg"]=[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><image href="`+dataSVG+`" width="80" height="40" /></svg>`)
        dataChild:=eng.Render(frame+`<img src=data.svg>`,medium)
        check("svg5: secure-static SVG admits embedded data SVG",fmt.Sprint(countForms(dataChild)),"2")
        check("svg5: embedded data SVG stays vector",fmt.Sprint(len(imagesOf(dataChild))),"0")
        cssData:=eng.Render(frame+`<div style="width:80px;height:40px;background:url(data.svg) no-repeat"></div>`,medium)
        check("svg5: CSS-only SVG closes data-image dependencies",fmt.Sprint(countForms(cssData)),"2")
        cssLocal:=eng.Render(frame+`<div style="width:80px;height:40px;background:url(local.svg) no-repeat"></div>`,medium)
        check("svg5: CSS-only SVG closes local symbol references",fmt.Sprint(countForms(cssLocal)),"2")
        pending:=true
        delayedCfg:=nomeapi.NewConfig();delayedCfg.BaseURL="https://svg5.test/"
        delayedCfg.Resolver("https",func(u string)resources.Outcome {
            if strings.HasSuffix(u,"/a.ttf") {return resources.Outcome{Kind:resources.Found,Bytes:realFont}}
            if pending {return resources.Outcome{Kind:resources.Deferred}}
            return resources.Outcome{Kind:resources.Found,Bytes:assets["logo.svg"]}
        })
        delayed:=nomeapi.New(delayedCfg);doc:=delayed.Expand(inline(`<image href=logo.svg width=80 height=40 />`));doc.Resolve(delayed)
        check("svg5: nested image deferral stays visible",fmt.Sprint(doc.Deferred()),"1")
        pending=false;doc.Resolve(delayed)
        check("svg5: completed nested image clears deferral",fmt.Sprint(doc.Deferred()),"0")
        check("svg5: retried nested image paints",fmt.Sprint(countForms(delayed.Emit(delayed.Project(doc,medium),doc))),"2")
        // SVG2 embedded content 12.3: the referencing image owns aspect fitting;
        // 100px = 75pt, and its 2:1 source fits 100x50 / 100x100 / 200x100.
        for _,tc:=range []struct{name,attrs string;w,h float64}{
            {"meet",`width=100 height=100`,75,37.5},
            {"none",`width=100 height=100 preserveAspectRatio=none`,75,75},
            {"slice",`width=100 height=100 preserveAspectRatio="xMaxYMax slice"`,150,75},
            {"natural",``,60,30},
            {"width only",`width=100`,75,37.5},
            {"height only",`height=100`,150,75},
        } {
            pdf:=eng.Render(inline(`<image href=logo.svg `+tc.attrs+` />`),medium)
            found:=false
            // Conservative bounds may expand by one LU per side: 2 * .75/64 pt.
            for _,b:=range regexp.MustCompile(`/BBox\s*\[([^]]+)\]`).FindAllSubmatch(readable(pdf),-1) {
                f:=strings.Fields(string(b[1]));if len(f)!=4 {continue};var box [4]float64
                for j:=range box {box[j],_=strconv.ParseFloat(f[j],64)}
                w,h:=box[2]-box[0],box[3]-box[1]
                if w>=tc.w && w<=tc.w+.0234375 && h>=tc.h && h<=tc.h+.0234375 {found=true}
            }
            check("svg5: nested SVG aspect/auto "+tc.name,fmt.Sprint(found),"true")
        }

        markerDoc:=eng.Expand(frame+`<ul style="list-style-image:url(logo.svg)"><li>parcel</li></ul>`);markerDoc.Resolve(eng)
        markerPr:=eng.Project(markerDoc,medium);markerTape:=port.NewCells();markerPr.DisplayList(eng,markerDoc,0,markerTape)
        markerCount:=0;hanging:=false
        for at:=int32(0);at<port.CellsLen(markerTape);at=displaylist.DlNext(markerTape,at) {if displaylist.DlOp(markerTape,at)==displaylist.DlImage(){markerCount++;if displaylist.DlImageX(markerTape,at)<0 {hanging=true}}}
        check("svg5: outside image marker has one occurrence",fmt.Sprint(markerCount),"1")
        check("svg5: outside image marker keeps its hanging glyph offset",fmt.Sprint(hanging),"true")
        clipDoc:=eng.Expand(frame+`<style>.clip5{position:absolute;left:0;top:0;width:40px;height:20px;overflow:hidden}.clip5::before{content:url(logo.svg)}</style><span class=clip5></span>`);clipDoc.Resolve(eng)
        clipPr:=eng.Project(clipDoc,medium);clipTape:=port.NewCells();clipPr.DisplayList(eng,clipDoc,0,clipTape);clipped:=false
        for at:=int32(0);at<port.CellsLen(clipTape);at=displaylist.DlNext(clipTape,at){if displaylist.DlOp(clipTape,at)==displaylist.DlClipPush(){start:=displaylist.DlClipPathAt(clipTape,at);if port.CellsAt(clipTape,start+2)==0 && port.CellsAt(clipTape,start+3)==0 && port.CellsAt(clipTape,start+4)==2560 && port.CellsAt(clipTape,start+7)==1280 {clipped=true}}}
        check("svg5: generated SVG keeps its ancestor overflow clip",fmt.Sprint(clipped),"true")
    }

    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://svg6.test/"
        cfg.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"ar.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:arabic}};if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Absent}})
        eng:=nomeapi.New(cfg); medium:=nomeapi.Medium{Inline:120*64,FirstRoom:80*64,NextRoom:80*64}
        frame:=`<style>`+fontCSS+`@page{size:120px 80px;margin:0}body{margin:0;font:16px A}</style>`
        svg:=func(defs,body string)string{return frame+`<svg width="120" height="80" viewBox="0 0 120 80"><defs>`+defs+`</defs>`+body+`</svg>`}
        linear:=eng.Render(svg(`<linearGradient id="g"><stop stop-color="red"/><stop offset=".4" stop-color="green"/><stop offset="1" stop-color="blue"/></linearGradient>`,`<rect id="gradrect" width="120" height="80" fill="url(#g)"/>`),medium)
        check("svg6: axial PDF shading",fmt.Sprint(bytes.Contains(linear,[]byte("/ShadingType 2"))),"true")
        check("svg6: multistop stitching",fmt.Sprint(bytes.Contains(linear,[]byte("/FunctionType 3"))),"true")
        check("svg6: pad extends",fmt.Sprint(bytes.Contains(linear,[]byte("/Extend [true true]"))),"true")
        radial:=eng.Render(svg(`<radialGradient id="g" fx=".2"><stop stop-color="white"/><stop offset="1" stop-color="blue"/></radialGradient>`,`<rect id="gradrect" width="120" height="80" fill="url(#g)"/>`),medium)
        check("svg6: radial PDF shading",fmt.Sprint(bytes.Contains(radial,[]byte("/ShadingType 3"))),"true")
        alpha:=eng.Render(svg(`<linearGradient id="g"><stop stop-color="red" stop-opacity="0"/><stop offset="1" stop-color="blue"/></linearGradient>`,`<rect id="gradrect" width="120" height="80" fill="url(#g)"/>`),medium)
        check("svg6: alpha shading soft mask",fmt.Sprint(bytes.Contains(alpha,[]byte("/SMask"))),"true")
        check("svg6: gradient stays vector",fmt.Sprint(len(imagesOf(alpha))),"0")
    }

    {
        frame:=`<html lang="en"><head><title>SVG compositing</title><style>`+fontCSS+`@page{size:640px 480px;margin:0}body{margin:0;font:16px A}svg{vertical-align:top}</style></head><body>`
        render:=func(body,profile string,ua bool)(pdf []byte,refusal string){
            defer func(){if x:=recover();x!=nil{refusal=fmt.Sprint(x)}}()
            cfg:=nomeapi.NewConfig();cfg.BaseURL="https://svg7.test/"
            cfg.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"ar.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:arabic}};if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Absent}})
            cfg.Setting("conformance",profile);if ua {cfg.Setting("pdf-ua","yes")}else{cfg.Setting("pdf-ua","no")}
            pdf=nomeapi.New(cfg).Render(frame+body+`</body></html>`,nomeapi.Medium{Inline:640*64,FirstRoom:480*64,NextRoom:480*64});return
        }
        graphic:=func(inner string)string{return `<svg width="120" height="80">`+inner+`</svg>`}
        group:=graphic(`<g opacity=".5"><rect width="80" height="80" fill="red"/><rect x="40" width="80" height="80" fill="blue"/></g>`)
        grouped,why:=render(group,"none",false)
        check("svg7: group opacity renders",why,"")
        check("svg7: isolated group is a separate Form",fmt.Sprint(bytes.Count(grouped,[]byte("/Subtype /Form"))),"2")
        check("svg7: opacity Form is an isolated transparency group",fmt.Sprint(bytes.Contains(grouped,[]byte("/I true /CS /DeviceRGB"))),"true")
        perPaint,_:=render(graphic(`<rect x="4" y="4" width="100" height="60" fill="red" stroke="blue" stroke-width="4" fill-opacity=".25" stroke-opacity=".75"/>`),"none",false)
        check("svg7: fill alpha has its own state",fmt.Sprint(bytes.Contains(perPaint,[]byte("/A64 << /ca"))),"true")
        check("svg7: stroke alpha has its own state",fmt.Sprint(bytes.Contains(perPaint,[]byte("/A192 << /ca"))),"true")
        check("svg7: stroke alpha reaches CA",fmt.Sprint(bytes.Contains(perPaint,[]byte("/CA"))),"true")
        check("svg7: per-paint alpha does not make an opacity Form",fmt.Sprint(bytes.Count(perPaint,[]byte("/Subtype /Form"))),"1")
        clipped,_:=render(graphic(`<defs><clipPath id="c"><rect width="40" height="80"/><circle cx="90" cy="40" r="25" clip-rule="evenodd"/></clipPath></defs><rect width="120" height="80" fill="blue" clip-path="url(#c)"/>`),"none",false)
        check("svg7: clip children use vector union alpha",fmt.Sprint(bytes.Contains(clipped,[]byte("/S /Alpha /G"))),"true")
        check("svg7: clipping never rasterizes",fmt.Sprint(len(imagesOf(clipped))),"0")
        content:=`<rect width="80" height="40" fill="blue"/>`
        instances:=`<svg width="80" height="40" aria-label="First">`+content+`</svg><svg width="80" height="40" aria-label="Second">`+content+`</svg><svg width="80" height="40" role="presentation">`+content+`</svg><svg width="80" height="40"><title>Title fallback</title>`+content+`</svg>`
        tagged,why:=render(instances,"none",true);logical:=string(inflated(tagged))
        check("svg7: labeled SVG satisfies UA finite checks",why,"")
        check("svg7: one Figure per meaningful occurrence",fmt.Sprint(strings.Count(logical,"/S /Figure ")),"3")
        shared,_:=render(instances[:strings.Index(instances,`<svg width="80" height="40"><title>`)],"none",true)
        check("svg7: shared SVG geometry remains one Form",fmt.Sprint(bytes.Count(shared,[]byte("/Subtype /Form"))),"1")
        for _,label:=range []string{"First","Second","Title fallback"}{check("svg7: alternative "+label,fmt.Sprint(strings.Contains(logical,"/Alt "+pdfWideText(label))),"true")}
        check("svg7: decorative occurrence is an Artifact",fmt.Sprint(strings.Contains(logical,"/Artifact BMC")),"true")
        data:=`data:image/svg+xml,`+neturl.PathEscape(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40" aria-label="Source aria"><title>Source title</title>`+content+`</svg>`)
        embedded,why:=render(`<img alt="Embedding" src="`+data+`"><img src="`+data+`">`,"none",true);logical=string(inflated(embedded))
        check("svg7: source fallback fills missing embedding alternative",why,"")
        check("svg7: embedding alternative wins",fmt.Sprint(strings.Contains(logical,"/Alt "+pdfWideText("Embedding"))),"true")
        check("svg7: SVG aria precedes source title",fmt.Sprint(strings.Contains(logical,"/Alt "+pdfWideText("Source aria"))&&!strings.Contains(logical,"/Alt "+pdfWideText("Source title"))),"true")
        _,why=render(group,"PDF/A-1b",false)
        check("svg7: PDF A1 names SVG transparency refusal",fmt.Sprint(strings.Contains(why,"forbids transparency")),"true")
        _,why=render(graphic(content),"PDF/A-1b",false)
        check("svg7: opaque SVG keeps the separate CIDSet refusal",fmt.Sprint(strings.Contains(why,"CIDSet inventory")&&!strings.Contains(why,"forbids transparency")),"true")
        arch,why:=render(group,"PDF/A-2b",false)
        check("svg7: PDF A2 SVG profile refusal",why,"")
        check("svg7: PDF A2 permits SVG groups",fmt.Sprint(why==""&&bytes.Contains(arch,[]byte("/S /Transparency"))),"true")
    }

    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://svg8.test/"
        cfg.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"ar.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:arabic}};if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Absent}})
        eng:=nomeapi.New(cfg)
        frame:=`<style>`+fontCSS+`@page{size:300px 120px;margin:0}body{margin:0;font:16px A}svg{vertical-align:top}</style>`
        source:=frame+`<svg width="300" height="120" aria-label="Chart"><g font-family="A" font-size="20"><text x="20" y="40">Jan</text><text x="120" y="40">Jun</text><text x="220" y="40">Dec</text></g></svg>`
        pdf:=eng.Render(source,nomeapi.Medium{Inline:300*64,FirstRoom:120*64,NextRoom:120*64})
        plain:=inflated(pdf)
        check("svg8: chart labels emitted as text",fmt.Sprint(bytes.Count(plain,[]byte(" Tf"))>=3),"true")
        check("svg8: fonts used only by SVG are embedded",fmt.Sprint(bytes.Contains(plain,[]byte("/FontFile2"))),"true")
        check("svg8: SVG text has ToUnicode",fmt.Sprint(bytes.Contains(plain,[]byte("/ToUnicode"))),"true")
        check("svg8: SVG Form names fonts",fmt.Sprint(bytes.Contains(plain,[]byte("/Font <<"))),"true")
        check("svg8: text stays vector",fmt.Sprint(len(imagesOf(pdf))),"0")
        render8:=func(body string)[]byte{return inflated(eng.Render(frame+`<svg width="300" height="120" font-family="A" font-size="20" aria-label="Labels">`+body+`</svg>`,nomeapi.Medium{Inline:300*64,FirstRoom:120*64,NextRoom:120*64}))}
        origins8:=func(raw []byte)[][2]float64{var points [][2]float64;for _,m:=range regexp.MustCompile(`1 0 0 1 ([0-9.-]+) ([0-9.-]+) Tm`).FindAllSubmatch(raw,-1){x,_:=strconv.ParseFloat(string(m[1]),64);y,_:=strconv.ParseFloat(string(m[2]),64);points=append(points,[2]float64{x,y})};return points}
        coords8:=func(raw []byte)string{return fmt.Sprint(origins8(raw))}
        check("svg8: x y positioning list starts independent chunks",coords8(render8(`<text x="10 40" y="40">II</text>`)),"[[7.5 60] [30 60]]")
        check("svg8: child absolute positions advance parent list indices",coords8(render8(`<text x="10 20 30" y="40">I<tspan x="80">I</tspan>I</text>`)),"[[7.5 60] [60 60] [22.5 60]]")
        check("svg8: font size inherits once across tspan",fmt.Sprint(bytes.Count(render8(`<g font-size="20"><text x="20" y="40" font-size="150%">I<tspan>I</tspan></text></g>`),[]byte("22.5 Tf"))),"2")
        check("svg8: font shorthand reaches positioned text",fmt.Sprint(bytes.Contains(render8(`<text x="20" y="40" style="font:italic bold 18px A">I</text>`),[]byte("13.5 Tf"))),"true")
        check("svg8: solid stroked glyph uses PDF render mode",fmt.Sprint(bytes.Contains(render8(`<text x="20" y="40" fill="none" stroke="blue" stroke-width="2">Stroke</text>`),[]byte("1 Tr"))),"true")
        gradient8:=render8(`<defs><linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient></defs><text x="20" y="40" fill="url(#g)">Fill</text><text x="20" y="80" fill="none" stroke="url(#g)" stroke-width="2">Stroke</text>`)
        check("svg8: gradient glyph paint retains native text",fmt.Sprint(bytes.Contains(gradient8,[]byte("/ShadingType 2"))&&bytes.Contains(gradient8,[]byte(" Tf"))&&bytes.Contains(gradient8,[]byte("/ToUnicode"))),"true")
        check("svg8: gradient stroke keeps native semantic text and a vector mask",fmt.Sprint(bytes.Contains(gradient8,[]byte("3 Tr"))&&bytes.Contains(gradient8,[]byte("/S /Alpha"))),"true")
        check("svg8: no rasterization for text effects",fmt.Sprint(bytes.Contains(gradient8,[]byte("/Subtype /Image"))),"false")
        actual8:=func(raw []byte)string{var result string;for _,m:=range regexp.MustCompile(`/ActualText <([0-9A-Fa-f]*)>`).FindAllSubmatch(raw,-1){wide,_:=hex.DecodeString(string(m[1]));var units []uint16;for i:=2;i+1<len(wide);i+=2{units=append(units,uint16(wide[i])<<8|uint16(wide[i+1]))};result+=string(utf16.Decode(units))};return result}
        normalized8:=render8(`<text x="20" y="40"> A <tspan> B </tspan> C </text>`)
        check("svg8: collapsed text keeps logical ActualText",actual8(normalized8),"A B C")
        preserved8:=render8(`<g xml:space="preserve"><text x="20" y="40"> A  B </text></g>`)
        check("svg8: xml space inherits through g",actual8(preserved8)," A  B ")
        normal8:=render8(`<g xml:space="preserve"><text x="20" y="40" style="white-space:normal"> A  B </text></g>`)
        check("svg8: CSS whitespace overrides xml space",actual8(normal8),"A B")
        check("svg8: preserved newline starts a new baseline",coords8(render8(`<text x="20" y="40" style="white-space:pre">I&#10;I</text>`)),"[[15 60] [15 42]]")
        check("svg8: zero size text paints no glyphs",fmt.Sprint(bytes.Contains(render8(`<text x="20" y="40" font-size="0">Invisible</text>`),[]byte(" Tf"))),"false")
        mixed8:=render8(`<style>@font-face{font-family:B;src:url(ar.ttf)}</style><text x="20" y="40" font-family="A,B">AببZ</text>`)
        check("svg8: mixed scripts use fallback font inside SVG only",fmt.Sprint(bytes.Count(mixed8,[]byte("/Subtype /Type0"))),"2")
        check("svg8: fallback shaping retains logical Unicode",actual8(mixed8),"AببZ")
        // Noto Arabic's two behs join as initial14/final11 and two dot214
        // marks (the existing script S2 HarfBuzz oracle above).
        check("svg8: Arabic uses joined contextual forms",fmt.Sprint(bytes.Contains(mixed8,[]byte("<000E>"))&&bytes.Contains(mixed8,[]byte("<000B>"))),"true")
        clipped8:=render8(`<defs><clipPath id="c"><text x="20" y="40"><tspan fill="none" stroke="red">Clip</tspan></text></clipPath></defs><rect width="300" height="120" fill="blue" clip-path="url(#c)"/>`)
        check("svg8: text clip ignores descendant paint properties",fmt.Sprint(bytes.Contains(clipped8,[]byte(" Tf"))&&bytes.Contains(clipped8,[]byte("/S /Alpha"))),"true")
        check("svg8: fill plus gradient stroke has one logical text",actual8(render8(`<defs><linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient></defs><text x="20" y="40" fill="blue" stroke="url(#g)">Both</text>`)),"Both")
        // Liberation Sans Bold's actual hmtx I advance and UPEM, scaled with
        // the common half-away LU rule; two advances determine the chunk.
        iu:=int64(metrics.Advance(realFont,cmap.GlyphFor(realFont,'I')));em:=int64(metrics.UnitsPerEm(realFont));iw:=float64((iu*20*64+em/2)/em)*3/256
        hidden8:=render8(`<defs><linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient></defs><text x="20" y="40" fill="url(#g)"><tspan visibility="hidden">I</tspan>I</text>`)
        cellWidth8:=strconv.FormatFloat(float64(2*((iu*20*64+em/2)/em))/64,'f',-1,64)
        check("svg8: hidden glyphs contribute full advance cells to gradient bounds",fmt.Sprint(regexp.MustCompile(`(?m)^`+regexp.QuoteMeta(cellWidth8)+` 0 0 [0-9.-]+ [0-9.-]+ [0-9.-]+ cm$`).Match(hidden8)),"true")
        check("svg8: hidden glyphs do not paint searchable text",actual8(hidden8),"I")
        foreignSource8:=`<svg xmlns="http://www.w3.org/2000/svg" width="300" height="120"><text font-family="A" font-size="20" x="20" y="40">I<tspan xmlns="urn:other">X</tspan>I</text></svg>`
        foreign8:=inflated(eng.Render(frame+`<style>img{display:block}</style><img width="300" height="120" src="data:image/svg+xml,`+neturl.PathEscape(foreignSource8)+`">`,nomeapi.Medium{Inline:300*64,FirstRoom:120*64,NextRoom:120*64}))
        check("svg8: foreign namespace tspan is not SVG text",actual8(foreign8),"II")
        tabPoints8:=origins8(render8(`<text x="20" y="40" style="white-space:pre">I&#9;I</text>`))
        space8:=float64((int64(metrics.Advance(realFont,cmap.GlyphFor(realFont,' ')))*20*64+em/2)/em)*8*3/256
        tabGot8:="missing";if len(tabPoints8)==3{tabGot8=fmt.Sprintf("%.6f",tabPoints8[2][0])}
        check("svg8: preserved tab advances to eight space stop",tabGot8,fmt.Sprintf("%.6f",15+space8))
        for _,tc:=range []struct{anchor,dir string;shift float64}{{"start","ltr",0},{"middle","ltr",-iw},{"end","ltr",-2*iw},{"start","rtl",-2*iw},{"middle","rtl",-iw},{"end","rtl",0}}{
            points:=origins8(render8(`<text x="100" y="40" text-anchor="`+tc.anchor+`" direction="`+tc.dir+`">II</text>`));got:="missing";if len(points)>0{got=fmt.Sprintf("%.6f",points[0][0])}
            check("svg8: direction aware anchor "+tc.anchor+" "+tc.dir,got,fmt.Sprintf("%.6f",75+tc.shift))
            dxPoints:=origins8(render8(`<text x="100" dx="10" y="40" text-anchor="`+tc.anchor+`" direction="`+tc.dir+`">II</text>`));dxGot:="missing";if len(dxPoints)>0{dxGot=fmt.Sprintf("%.6f",dxPoints[0][0])}
            check("svg8: anchoring retains initial dx "+tc.anchor+" "+tc.dir,dxGot,fmt.Sprintf("%.6f",82.5+tc.shift))
        }

    }

    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://svg9.test/"
        cfg.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Absent}})
        eng:=nomeapi.New(cfg)
        frame9:=`<style>`+fontCSS+`@page{size:240px 160px;margin:0}body{margin:0;font:16px A}svg{vertical-align:top}</style>`
        render9:=func(defs,body string)[]byte{return inflated(eng.Render(frame9+`<svg width="240" height="160"><defs>`+defs+`</defs>`+body+`</svg>`,nomeapi.Medium{Inline:240*64,FirstRoom:160*64,NextRoom:160*64}))}
        pattern9:=`<pattern id="p" width="20" height="20" patternUnits="userSpaceOnUse"><rect width="10" height="10" fill="blue"/></pattern>`
        patterned9:=render9(pattern9,`<rect width="240" height="160" fill="url(#p)"/>`)
        check("svg9: SVG paint uses native tiling patterns",fmt.Sprint(bytes.Contains(patterned9,[]byte("/PatternType 1"))),"true")
        check("svg9: pattern cell is a reusable vector Form",fmt.Sprint(bytes.Count(patterned9,[]byte("/Subtype /Form"))),"2")
        inherited9:=render9(pattern9+`<pattern id="q" href="#p" patternTransform="rotate(20)"/>`,`<rect width="240" height="160" fill="url(#q)"/>`)
        check("svg9: inherited pattern paints",fmt.Sprint(bytes.Contains(inherited9,[]byte("/PatternType 1"))),"true")
        gradient9:=render9(`<linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient><pattern id="p" width="20" height="20" patternUnits="userSpaceOnUse"><rect width="20" height="20" fill="url(#g)"/></pattern>`,`<rect width="240" height="160" fill="url(#p)"/>`)
        check("svg9: pattern cell retains shading resources",fmt.Sprint(bytes.Contains(gradient9,[]byte("/ShadingType 2"))),"true")
        arrow9:=`<marker id="a" markerWidth="10" markerHeight="10" refX="5" refY="5" orient="auto" markerUnits="userSpaceOnUse"><path d="M0 0L10 5 0 10Z" fill="red"/></marker>`
        marked9:=render9(arrow9,`<path d="M20 80L100 80L200 120" fill="none" stroke="blue" marker-start="url(#a)" marker-mid="url(#a)" marker-end="url(#a)"/>`)
        check("svg9: marker instances reuse one Form",fmt.Sprint(bytes.Count(marked9,[]byte("/Subtype /Form"))),"2")
        check("svg9: start mid end each invoke the marker",fmt.Sprint(len(regexp.MustCompile(`\sDo\s`).FindAll(marked9,-1))),"4")
        shorthand9:=render9(arrow9,`<path d="M20 80L100 80L200 120" fill="none" stroke="blue" style="marker:url(#a)"/>`)
        check("svg9: marker shorthand matches longhands",fmt.Sprint(bytes.Equal(marked9,shorthand9)),"true")
        check("svg9: patterns and markers stay vector",fmt.Sprint(bytes.Contains(patterned9,[]byte("/Subtype /Image"))||bytes.Contains(marked9,[]byte("/Subtype /Image"))),"false")
        repeated9:=render9(pattern9,`<rect width="200" height="120" fill="url(#p)"/><rect width="200" height="120" fill="url(#p)"/>`)
        check("svg9: equivalent pattern resources reuse one PDF object",fmt.Sprint(bytes.Count(repeated9,[]byte("/PatternType 1"))),"1")
        check("svg9: equivalent pattern content reuses one Form",fmt.Sprint(bytes.Count(repeated9,[]byte("/Subtype /Form"))),"2")
        stroked9:=render9(pattern9,`<path d="M20 20H220V140H20Z" fill="none" stroke="url(#p)" stroke-width="12" stroke-dasharray="20 10"/>`)
        check("svg9: patterns support native dashed strokes",fmt.Sprint(bytes.Contains(stroked9,[]byte("/PatternType 1"))&&bytes.Contains(stroked9,[]byte("15 7.5 ] 0 d"))&&bytes.Contains(stroked9,[]byte("S\nQ"))),"true")
        empty9:=render9(pattern9+`<pattern id="q" href="" xlink:href="#p"/>`,`<rect width="200" height="120" fill="url(#q)"/>`)
        check("svg9: empty SVG2 href wins over XLink",fmt.Sprint(bytes.Contains(empty9,[]byte("/PatternType 1"))),"false")
        cycle9:=render9(`<pattern id="p" href="#p" width="20" height="20"/>`,`<rect width="200" height="120" fill="url(#p)"/>`)
        check("svg9: template cycles do not paint",fmt.Sprint(bytes.Contains(cycle9,[]byte("/PatternType 1"))),"false")
        inheritedMarker9:=render9(arrow9,`<g marker-start="url(#a)" marker-mid="url(#a)" marker-end="url(#a)"><path d="M20 80L100 80L200 120" fill="none" stroke="blue"/></g>`)
        check("svg9: marker properties inherit",fmt.Sprint(len(regexp.MustCompile(`\sDo\s`).FindAll(inheritedMarker9,-1))),"4")
        override9:=render9(arrow9,`<path d="M20 80L100 80L200 120" fill="none" stroke="blue" style="marker:url(#a);marker-mid:none"/>`)
        check("svg9: longhand overrides marker shorthand",fmt.Sprint(len(regexp.MustCompile(`\sDo\s`).FindAll(override9,-1))),"3")
        attribute9:=render9(arrow9,`<path d="M20 80L100 80L200 120" fill="none" stroke="blue" marker="url(#a)" marker-start="none"/>`)
        check("svg9: explicit presentation longhand overrides shorthand",fmt.Sprint(len(regexp.MustCompile(`\sDo\s`).FindAll(attribute9,-1))),"3")
        zero9:=render9(strings.ReplaceAll(arrow9,`markerWidth="10"`,`markerWidth="0"`),`<path d="M20 80H200" stroke="blue" marker-end="url(#a)"/>`)
        check("svg9: zero marker viewport paints nothing",fmt.Sprint(bytes.Count(zero9,[]byte("/Subtype /Form"))),"1")
        strokeUnits9:=render9(strings.ReplaceAll(arrow9,`userSpaceOnUse`,`strokeWidth`),`<path d="M20 80H200" stroke-width="0" marker-end="url(#a)"/>`)
        check("svg9: zero stroke width suppresses strokeWidth marker",fmt.Sprint(bytes.Count(strokeUnits9,[]byte("/Subtype /Form"))),"1")
        userUnits9:=render9(arrow9,`<path d="M20 80H200" stroke-width="0" marker-end="url(#a)"/>`)
        check("svg9: user space marker survives zero stroke width",fmt.Sprint(bytes.Count(userUnits9,[]byte("/Subtype /Form"))),"2")
        textPattern9:=render9(`<pattern id="p" width="80" height="40" patternUnits="userSpaceOnUse"><text font-family="A" x="0" y="30">Tile</text></pattern>`,`<rect width="200" height="120" fill="url(#p)"/>`)
        check("svg9: pattern text enters native font subset closure",fmt.Sprint(bytes.Contains(textPattern9,[]byte("/ToUnicode"))&&bytes.Contains(textPattern9,[]byte(" Tf"))&&bytes.Contains(textPattern9,[]byte("/FontFile2"))),"true")
        patternText9:=render9(pattern9,`<text font-family="A" font-size="40" x="20" y="80" fill="url(#p)">Tile</text>`)
        check("svg9: patterned text retains native mask and semantic glyphs",fmt.Sprint(bytes.Contains(patternText9,[]byte("/PatternType 1"))&&bytes.Contains(patternText9,[]byte("3 Tr"))&&bytes.Contains(patternText9,[]byte("/ToUnicode"))&&bytes.Contains(patternText9,[]byte("/Subtype /Image"))==false),"true")
        patternTextStroke9:=render9(pattern9,`<text font-family="A" font-size="40" x="20" y="80" fill="none" stroke="url(#p)" stroke-width="3">Tile</text>`)
        check("svg9: patterned glyph strokes remain vector",fmt.Sprint(bytes.Contains(patternTextStroke9,[]byte("/PatternType 1"))&&bytes.Contains(patternTextStroke9,[]byte("3 Tr"))&&bytes.Contains(patternTextStroke9,[]byte("S\n"))&&bytes.Contains(patternTextStroke9,[]byte("/Subtype /Image"))==false),"true")
        circleResource9:=render9(`<pattern id="p" width="32" height="24" patternUnits="userSpaceOnUse" viewBox="0 0 20 10" preserveAspectRatio="none"><circle cx="15" cy="5" r="4" fill="yellow"/></pattern>`,`<rect width="240" height="160" fill="url(#p)"/>`)
        check("svg9: enlarged pattern viewport retains small circles",fmt.Sprint(bytes.Contains(circleResource9,[]byte(" c\n"))&&bytes.Contains(circleResource9,[]byte("0.99609375 0.99609375 0 rg"))),"true")


    }


    // D1162, WebP container dimensions and PDF route: RIFF/VP8L spec.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://webp.test/"
        cfg.Resolver("https",func(u string)resources.Outcome{
            if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}}
            b,e:=os.ReadFile(filepath.Join(os.Args[1],"..","webp",filepath.Base(u)));if e!=nil{return resources.Outcome{Kind:resources.Absent}};return resources.Outcome{Kind:resources.Found,Bytes:b}
        })
        eng:=nomeapi.New(cfg)
        for _,name:=range []string{"lossless","lossless-fast","lossy"}{
            d:=eng.Expand(`<img id=w src="`+name+`.webp" alt="WebP sample">`);d.Resolve(eng)
            w,h,ok:=d.ImageOf(byID(d,"w"));check("webp: intrinsic dimensions "+name,fmt.Sprintf("%d %d %v",w,h,ok),"17 11 true")
            pdf:=inflated(eng.Render(`<style>@page{size:200px 200px;margin:0}body{margin:0}</style><img src="`+name+`.webp">`,nomeapi.Medium{Inline:200*64,FirstRoom:200*64,NextRoom:200*64}))
            check("webp: image XObject "+name,fmt.Sprint(bytes.Contains(pdf,[]byte("/Subtype /Image"))),"true")
            check("webp: alpha soft mask "+name,fmt.Sprint(bytes.Contains(pdf,[]byte("/SMask"))),"true")
        }
        for _,name:=range []string{"animated-offset-blend0","animated-offset-blend2"}{
            d:=eng.Expand(`<img id=w src="`+name+`.webp">`);d.Resolve(eng)
            w,h,ok:=d.ImageOf(byID(d,"w"));check("webp: animated first canvas "+name,fmt.Sprintf("%d %d %v",w,h,ok),"23 19 true")
        }
        renderWebp:=func(css,body string)[]byte{return inflated(eng.Render(`<html lang=en><title>WebP</title><style>`+fontCSS+`body{font:16px A;margin:0}`+css+`</style>`+body,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64}))}
        check("webp: background uses the common image painter",fmt.Sprint(bytes.Contains(renderWebp(`div{width:100px;height:100px;background:url(lossless.webp) no-repeat}`,`<div></div>`),[]byte("/Subtype /Image"))),"true")
        typed:=eng.Expand(`<style>div{width:100px;height:100px;background-image:image-set("lossless.webp" type("image/webp") 1x)}</style><div></div>`);typed.Resolve(eng)
        check("webp: image-set MIME type is admitted",fmt.Sprint(bytes.Contains(inflated(eng.Emit(eng.Project(typed,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64}),typed)),[]byte("/Subtype /Image"))),"true")
        geometry:=eng.Expand(`<style>body{margin:0}img{display:block;width:100px;height:100px;object-fit:contain;object-position:right bottom}</style><img src=lossless.webp>`);geometry.Resolve(eng)
        projected:=eng.Project(geometry,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64});tape:=port.NewCells();projected.DisplayList(eng,geometry,0,tape)
        dims:="missing";for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at){if displaylist.DlOp(tape,at)==displaylist.DlImage(){dims=fmt.Sprintf("%d %d %d %d",displaylist.DlImageX(tape,at),displaylist.DlImageY(tape,at),displaylist.DlImageW(tape,at),displaylist.DlImageH(tape,at))}}
        check("webp: contain keeps 17:11 ratio and bottom alignment",dims,"0 2259 6400 4141")

        // ISO32000-1 8.7.3.1: a tiling pattern's Matrix maps to default page
        // coordinates. CSS 100px box, 68px tile, right edge: 32px+32px=64px=48pt.
        for _,source:=range []string{"lossless.webp","rgba.png"}{
            backgroundPDF:=renderWebp(`@page{size:200px 200px;margin:32px}div{width:100px;height:100px;background:url(`+source+`) no-repeat right bottom;background-size:68px 44px}`,`<div></div>`)
            matrix:=regexp.MustCompile(`/Matrix\s*\[\s*1\s+0\s+0\s+1\s+([-0-9.]+)`).FindSubmatch(backgroundPDF)
            got:="missing";if len(matrix)>1{got=string(matrix[1])}
            check("webp: background page offset "+source,got,"48")
        }
        check("webp: opaque pixels need no soft mask",fmt.Sprint(bytes.Contains(renderWebp(``, `<img src=lossless-opaque-m6.webp>`),[]byte("/SMask"))),"false")
        cfg.Setting("pdf-ua","yes");taggedEng:=nomeapi.New(cfg)
        taggedWebp:=inflated(taggedEng.Render(`<html lang=en><title>WebP alternatives</title><style>`+fontCSS+`body{font:16px A}</style><img src=lossless.webp alt="WebP proof">`,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64}))
        check("webp: tagged Figure retains its authored alternative",fmt.Sprint(bytes.Contains(taggedWebp,[]byte("/S /Figure"))&&bytes.Contains(taggedWebp,[]byte("/Alt "+pdfWideText("WebP proof")))),"true")
        cfg.Setting("pdf-ua","no");nomeapi.New(cfg)

    }

    // D1156: MathML foundations, production callers before implementation.
    {
        mathFont,err:=os.ReadFile(filepath.Join(os.Args[1],"..","fonts","STIXTwoMath-Regular.ttf"));if err!=nil{panic(err)}
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://math10.test/"
        cfg.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"math.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:mathFont}};return resources.Outcome{Kind:resources.Found,Bytes:realFont}})
        eng:=nomeapi.New(cfg)
        frame:=`<style>`+fontCSS+`@font-face{font-family:M;src:url(math.ttf)}body{margin:0;font:16px A}math{font:32px M}</style>`
        render:=func(body string)[]byte{return inflated(eng.Render(frame+body,nomeapi.Medium{Inline:400*64,FirstRoom:240*64,NextRoom:240*64}))}
        check("math10: a single mi automatically selects mathematical italic",fmt.Sprint(bytes.Contains(render(`<math><mi>x</mi></math>`),[]byte("D835DC65"))),"true")
        check("math10: explicit normal suppresses automatic italic",fmt.Sprint(bytes.Contains(render(`<math><mi mathvariant=normal>x</mi></math>`),[]byte("D835DC65"))),"false")
        check("math10: mspace changes geometry",fmt.Sprint(!bytes.Equal(render(`<math><mi>x</mi><mi>y</mi></math>`),render(`<math><mi>x</mi><mspace width="1em"/><mi>y</mi></math>`))),"true")
        check("math10: dictionary spacing changes geometry",fmt.Sprint(!bytes.Equal(render(`<math><mi>x</mi><mo>+</mo><mi>y</mi></math>`),render(`<math><mi>x</mi><mo lspace=0 rspace=0>+</mo><mi>y</mi></math>`))),"true")
        // Thirty MathML elements add >375 sparse cells: enough to look like
        // another node if used lengths count the footer as dense style rows.
        check("math10: many sparse math styles never invent DOM nodes",fmt.Sprint(bytes.Contains(render(`<math>`+strings.Repeat(`<mi>x</mi>`,30)+`</math>`),[]byte("D835DC65"))),"true")
        displayDoc:=eng.Expand(frame+`<math id=dm display=block><mi>x</mi></math>`)
        check("math10: block attribute has block computed display",displayDoc.Value(byID(displayDoc,"dm"),"display"),"block")
        check("math10: display block changes placement",fmt.Sprint(!bytes.Equal(render(`<p>before<math><mi>x</mi></math>after</p>`),render(`<p>before<math display=block><mi>x</mi></math>after</p>`))),"true")
        // The independent STIX fixture has UPEM=1000. At 32px (2048 LU),
        // x/y advances 559/510 -> 1145/1044; plus 720 -> 1475;
        // each infix space is round(2048*4/18)=455. Ink top=558,
        // bottom=220 -> 1143/451. Core 3.3.1.2 adds x italic correction
        // round(10*2048/1000)=20 before upright plus, and y correction 31
        // at the outer row end: width 4574+20+31=4625.
        meta:=func(e *nomeapi.Engine,prefix,body string)[]int32{
            d:=e.Expand(prefix+body);d.Resolve(e);facts,model:=port.NewCells(),port.NewCells();d.LayoutFacts(e,facts,model)
            texts:=port.NewCells();d.TextPass(e,facts,model,port.NewCells(),port.NewCells(),texts,port.NewCells(),port.NewCells(),port.NewCells(),port.NewCells(),400*64,wm.WmLtr())
            for b:=int32(0);b<d.BoxCount(e);b++{if d.BoxAt(e,b,boxtree.BfEl())==byID(d,"q"){return []int32{mathpass.MpMode(texts,b),bmAt(model,b,blocklayout.BmInlineSize()),bmAt(model,b,blocklayout.BmBlockSize()),bmAt(model,b,blocklayout.BmBaseFirst())}}};return nil
        }
        check("math10: row width ink metrics baseline and full-coverage mode",fmt.Sprint(meta(eng,frame,`<math id=q><mi>x</mi><mo>+</mo><mi>y</mi></math>`)),"[0 4625 1594 1143]")
        check("math10: mspace has independent width ascent and depth",fmt.Sprint(meta(eng,frame,`<math id=q><mspace width=".5em" height="1em" depth=".25em"/></math>`)),"[0 1024 2560 2048]")
        check("math10: ex lengths use the MATH face x-height",fmt.Sprint(meta(eng,frame,`<math id=q><mspace width="1ex" height="1em"/></math>`)),"[0 969 2048 2048]")
        check("math10: explicit mrow equals inferred row metrics",fmt.Sprint(meta(eng,frame,`<math id=q><mrow><mi>x</mi><mo>+</mo><mi>y</mi></mrow></math>`)),"[0 4625 1594 1143]")
        points:=func(body string)map[int32][][3]int32{
            d:=eng.Expand(frame+body);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:400*64,FirstRoom:240*64,NextRoom:240*64});tape:=port.NewCells();pr.DisplayList(eng,d,0,tape)
            out:=map[int32][][3]int32{};for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at){if displaylist.DlOp(tape,at)==displaylist.DlGlyphs()||displaylist.DlOp(tape,at)==29{for i:=int32(0);i<displaylist.DlGlyphCount(tape,at);i++{g:=displaylist.DlGlyphId(tape,at,i);out[g]=append(out[g],[3]int32{displaylist.DlGlyphX(tape,at,i),displaylist.DlGlyphY(tape,at,i),displaylist.DlGlyphSize(tape,at)})}}};return out
        }
        row:=points(`<math><mi>x</mi><mo>+</mo><mi>y</mi></math>`)
        positions:="missing";if len(row[3354])==1&&len(row[1196])==1&&len(row[3355])==1{positions=fmt.Sprint(row[1196][0][0]-row[3354][0][0],row[3355][0][0]-row[3354][0][0])}
        check("math10: dictionary spaces reach native glyph positions",positions,"1620 3550")
        line:=points(`<p>I<math><mi>x</mi></math>I</p>`);ii:=cmap.GlyphFor(realFont,'I');aligned:=len(line[ii])==2&&len(line[3354])==1
        if aligned{aligned=line[ii][0][1]==line[3354][0][1]&&line[ii][1][1]==line[3354][0][1]}
        check("math10: an atomic math baseline agrees with surrounding HTML glyphs",fmt.Sprint(aligned),"true")
        positionedMath:=points(`<div style="position:absolute;left:20px;top:30px;width:300px"><p>I<math><mi>x</mi></math>I</p></div>`)
        check("math10: positioned paragraphs place atomic math contents",fmt.Sprint(len(positionedMath[3354])),"1")
        script:=points(`<math><mrow scriptlevel=1><mi>x</mi></mrow></math>`);scriptSize:=int32(-1);if len(script[3354])==1{scriptSize=script[3354][0][2]}
        check("math10: scriptlevel uses STIX 70 percent",fmt.Sprint(scriptSize),"1434")
        depth:=points(`<math><mrow style="math-depth:add(2);math-style:compact"><mi>x</mi></mrow></math>`);depthSize:=int32(-1);if len(depth[3354])==1{depthSize=depth[3354][0][2]}
        check("math10: CSS math-depth reaches glyph size",fmt.Sprint(depthSize),"1126")
        normal:=points(`<math><mi style="text-transform:none">x</mi></math>`)
        check("math10: text-transform none selects upright glyph",fmt.Sprint(len(normal[279])==1&&len(normal[3354])==0),"true")
        check("math10: MATH face is preferred over an ordinary first face",fmt.Sprint(meta(eng,frame+`<style>math{font-family:A}</style>`,`<math id=q><mi>x</mi></math>`)),"[0 1165 1001 981]")
        fallbackCfg:=nomeapi.NewConfig();fallbackCfg.BaseURL="https://math10.test/";fallbackCfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});fallbackEng:=nomeapi.New(fallbackCfg)
        fallback:=meta(fallbackEng,`<style>`+fontCSS+`body{margin:0;font:16px A}math{font:32px A}</style>`,`<math id=q><mi>x</mi></math>`)
        check("bundled fonts: STIX supplies MATH absent from authored faces",fmt.Sprint(len(fallback)==4&&fallback[0]&1==0),"true")
        refused:=meta(eng,frame,`<math id=q><mtext>`+strings.Repeat("x",16385)+`</mtext></math>`)
        check("math10: oversized token refuses atomically with observable mode",fmt.Sprint(refused[:2]),"[8 0]")
        ctx:=port.NewCells();otmath.OmOpen(mathFont,ctx)
        check("math10: actual vendored STIX MATH constant",fmt.Sprint(otmath.OmConstant(mathFont,ctx,5)),"258")
        check("math10: actual vendored STIX italic correction",fmt.Sprint(otmath.OmItalic(mathFont,ctx,3354)),"10")
        for _,tc:=range []struct{name,body string;want int32}{
            {"explicit missing form keeps dictionary default",`<math><mi>x</mi><mo form=postfix>+</mo><mi>y</mi></math>`,1734},
            {"percentage operator spacing uses dictionary basis",`<math><mi>x</mi><mo lspace="200%">+</mo><mi>y</mi></math>`,2075},
            {"negative operator spacing is a signed length",`<math><mi>x</mi><mo lspace="-1em">+</mo><mi>y</mi></math>`,-883},
            {"form values are ASCII case insensitive",`<math><mi>x</mi><mo form=PREFIX>+</mo><mi>y</mi></math>`,1165},
            {"space-like children do not change prefix inference",`<math><mspace width="1em"/><mo>+</mo><mi>x</mi></math>`,2048},
            {"grouped operator inherits outer form",`<math><mrow><mo>+</mo></mrow><mi>x</mi></math>`,0},
        }{g:=points(tc.body);got:=int32(-99999);if len(g[1196])==1{got=g[1196][0][0]};check("math10: "+tc.name,fmt.Sprint(got),fmt.Sprint(tc.want))}
        multi:=points(`<math><mi style="text-transform:math-auto">xy</mi></math>`)
        check("math10: math-auto leaves multi-character identifiers upright",fmt.Sprint(len(multi[279])==1&&len(multi[280])==1&&len(multi[3354])==0),"true")
        // D1157 Slice 11: these production assertions run RED on D1156.
        for _,body:=range []string{
            `<mfrac><mn>1</mn><mn>2</mn></mfrac>`,
            `<msqrt><mi>x</mi></msqrt>`, `<mroot><mi>x</mi><mn>3</mn></mroot>`,
            `<msub><mi>x</mi><mn>2</mn></msub>`, `<msup><mi>x</mi><mn>2</mn></msup>`,
            `<msubsup><mi>x</mi><mn>1</mn><mn>2</mn></msubsup>`,
            `<munder><mo>∑</mo><mi>i</mi></munder>`, `<mover><mi>x</mi><mo>→</mo></mover>`,
            `<munderover><mo>∑</mo><mi>i</mi><mn>8</mn></munderover>`,
        } { check("math11: full construction coverage "+body,fmt.Sprint(meta(eng,frame,`<math id=q>`+body+`</math>`)[0]),"0") }
        n2:=cmap.GlyphFor(mathFont,'2');n3:=cmap.GlyphFor(mathFont,'3')
        sup11:=points(`<math><msup><mi>x</mi><mn>2</mn></msup></math>`)
        check("math11: superscript rises and scales to 70 percent",fmt.Sprint(len(sup11[n2])==1&&sup11[n2][0][1]<sup11[3354][0][1]&&sup11[n2][0][2]==1434),"true")
        sub11:=points(`<math><msub><mi>x</mi><mn>2</mn></msub></math>`)
        check("math11: subscript lowers and scales to 70 percent",fmt.Sprint(len(sub11[n2])==1&&sub11[n2][0][1]>sub11[3354][0][1]&&sub11[n2][0][2]==1434),"true")
        root11:=points(`<math><mroot><mi>x</mi><mn>3</mn></mroot></math>`)
        check("math11: root degree uses 55 percent",fmt.Sprint(len(root11[n3])==1&&root11[n3][0][2]==1126),"true")
        check("math11: linethickness changes native rule paint",fmt.Sprint(!bytes.Equal(render(`<math><mfrac><mn>1</mn><mn>2</mn></mfrac></math>`),render(`<math><mfrac linethickness=0><mn>1</mn><mn>2</mn></mfrac></math>`))),"true")
        check("math11: display fractions preserve child size",fmt.Sprint(points(`<math display=block><mfrac><mn>2</mn><mn>3</mn></mfrac></math>`)[n2][0][2]),"2048")
        check("math11: compact fractions scale child size",fmt.Sprint(points(`<math><mfrac><mn>2</mn><mn>3</mn></mfrac></math>`)[n2][0][2]),"1434")
        accent11:=points(`<math><mover accent=true><mi>x</mi><mo>→</mo></mover></math>`)
        arrow11:=cmap.GlyphFor(mathFont,'→')
        check("math11: explicit accents preserve size and rise",fmt.Sprint(len(accent11[arrow11])==1&&accent11[arrow11][0][2]==2048&&accent11[arrow11][0][1]<accent11[3354][0][1]),"true")
        // Independent STIX arithmetic at 2048 LU: one/two widths1014,
        // ascents1309/1319, compact widths710 and ascents916/923.
        check("math11: compact fraction exact box constants",fmt.Sprint(meta(eng,frame,`<math id=q><mfrac><mn>1</mn><mn>2</mn></mfrac></math>`)),"[0 838 3312 2114]")
        check("math11: superscript exact box constants",fmt.Sprint(meta(eng,frame,`<math id=q><msup><mi>x</mi><mn>2</mn></msup></math>`)),"[0 1957 1680 1660]")
        check("math11: subscript exact box constants",fmt.Sprint(meta(eng,frame,`<math id=q><msub><mi>x</mi><mn>2</mn></msub></math>`)),"[0 1937 1411 981]")
        ak11:=points(`<math><msup><mi mathvariant=normal>A</mi><mn>2</mn></msup></math>`)
        akDelta11:=int32(-999);if len(ak11[n2])==1&&len(ak11[3])==1{akDelta11=ak11[n2][0][0]-ak11[3][0][0]}
        check("math11: top-right math kern reaches script placement",fmt.Sprint(akDelta11),"1335")
        check("math11: Core ignores legacy fraction alignments",fmt.Sprint(bytes.Equal(render(`<math><mfrac><mn>1</mn><mn>234</mn></mfrac></math>`),render(`<math><mfrac numalign=left denomalign=right><mn>1</mn><mn>234</mn></mfrac></math>`))),"true")
        check("math11: invalid fraction child count falls back without unsupported mode",fmt.Sprint(meta(eng,frame,`<math id=q><mfrac><mi>x</mi></mfrac></math>`)[0]),"0")
        check("math11: negative fraction rule equals zero",fmt.Sprint(bytes.Equal(render(`<math><mfrac linethickness=-1px><mn>1</mn><mn>2</mn></mfrac></math>`),render(`<math><mfrac linethickness=0><mn>1</mn><mn>2</mn></mfrac></math>`))),"true")
        check("math11: percentage fraction rule equals absolute length",fmt.Sprint(bytes.Equal(render(`<math><mfrac linethickness=200%><mn>1</mn><mn>2</mn></mfrac></math>`),render(`<math><mfrac linethickness=4.34375px><mn>1</mn><mn>2</mn></mfrac></math>`))),"true")
        check("math11: compact movable limits use script placement",fmt.Sprint(points(`<math><munderover><mo>∑</mo><mi>i</mi><mn>8</mn></munderover></math>`)),fmt.Sprint(points(`<math><msubsup><mo>∑</mo><mi>i</mi><mn>8</mn></msubsup></math>`)))
        wrapped11:=points(`<math><msub><mrow><mo>∫</mo></mrow><mn>2</mn></msub></math>`)
        check("math11: embellished operator keeps largeop italic correction",fmt.Sprint(wrapped11),fmt.Sprint(points(`<math><msub><mo>∫</mo><mn>2</mn></msub></math>`)))
        check("math11: empty square root still paints its native radical",fmt.Sprint(len(points(`<math><msqrt/></math>`)[1657])),"1")
        hidden11:=points(`<math><msup><mi style="visibility:hidden">x</mi><mn>2</mn></msup></math>`)
        check("math11: hidden math token keeps layout but does not paint",fmt.Sprint(len(hidden11[3354])==0&&len(hidden11[n2])==1),"true")
        deep11:=points(`<math><msup><mi>x</mi><msup><mi>y</mi><mn>2</mn></msup></msup></math>`)
        check("math11: nested scripts use STIX scriptscript ratio",fmt.Sprint(deep11[n2][0][2]),"1127")
        overridden11:=points(`<math><msup><mi>x</mi><mn scriptlevel=0>2</mn></msup></math>`)
        check("math11: explicit scriptlevel overrides automatic increment",fmt.Sprint(overridden11[n2][0][2]),"2048")
        under11:=points(`<math><munder accentunder=true><mi>x</mi><mo stretchy=false>_</mo></munder></math>`)
        underscore11:=cmap.GlyphFor(mathFont,'_')
        check("math11: accentunder preserves parent font size",fmt.Sprint(under11[underscore11][0][2]),"2048")
        check("math11: indexed root exact kern and raise geometry",fmt.Sprint(meta(eng,frame,`<math id=q><mroot><mi>x</mi><mn>3</mn></mroot></math>`)),"[0 2924 2591 1454]")
        check("math11: wide root index keeps negative after-degree kern",fmt.Sprint(meta(eng,frame,`<math id=q><mroot><mi>x</mi><mn>333</mn></mroot></math>`)),"[0 3909 2591 1454]")
        mark11:=points(`<math><mover accent=true><mi>x</mi><mo stretchy=false>̂</mo></mover></math>`)
        markDelta11:=int32(-9999);if len(mark11[732])==1{markDelta11=mark11[732][0][1]-mark11[3354][0][1]}
        check("math11: accent clearance preserves negative ink descent",fmt.Sprint(markDelta11),"84")
        // D1158 Slice 12: independent STIX/Core expectations, initially RED.
        matrix12:=`<mrow><mo>(</mo><mtable><mtr><mtd><mfrac><mn>1</mn><mn>2</mn></mfrac></mtd><mtd><mfrac><mn>2</mn><mn>3</mn></mfrac></mtd><mtd><mfrac><mn>3</mn><mn>4</mn></mfrac></mtd></mtr><mtr><mtd><mfrac><mn>2</mn><mn>2</mn></mfrac></mtd><mtd><mfrac><mn>3</mn><mn>3</mn></mfrac></mtd><mtd><mfrac><mn>4</mn><mn>4</mn></mfrac></mtd></mtr><mtr><mtd><mfrac><mn>3</mn><mn>2</mn></mfrac></mtd><mtd><mfrac><mn>4</mn><mn>3</mn></mfrac></mtd><mtd><mfrac><mn>5</mn><mn>4</mn></mfrac></mtd></mtr></mtable><mo>)</mo></mrow>`
        // FontTools independently derives columns 3063 LU each, rows from
        // compact fraction constants + 0.5ex/0.4em padding, then assemblies.
        check("math12: matrix exact independent STIX box",fmt.Sprint(meta(eng,frame,`<math id=q style="font-size:40px">`+matrix12+`</math>`)),"[0 11667 16156 8738]")
        for _,body:=range []string{`<mtable><mtr><mtd><mn>1</mn></mtd></mtr></mtable>`,`<mmultiscripts><mi>x</mi><mn>1</mn><mn>2</mn></mmultiscripts>`,`<mpadded width="2em" height="1em" depth=".25em"><mi>x</mi></mpadded>`,`<mphantom><mi>x</mi></mphantom>`,`<merror><mtext>error</mtext></merror>`,`<ms>string</ms>`,`<semantics><mi>x</mi><annotation>metadata</annotation></semantics>`,`<maction selection=2><mi>x</mi><mi>y</mi></maction>`,`<unknown><mi>x</mi></unknown>`} {
            check("math12: Core box coverage "+body,fmt.Sprint(meta(eng,frame,`<math id=q>`+body+`</math>`)[0]),"0")
        }
        tensorA12:=points(`<math><mmultiscripts><mi mathvariant=normal>A</mi><none/><mn>2</mn></mmultiscripts></math>`)
        // Core 3.4.3 positions tensors by advance + italic correction;
        // unlike msubsup it does not add the MathKern attachment correction.
        check("math12: tensor placement follows Core advance arithmetic",fmt.Sprint(tensorA12[n2][0][0]-tensorA12[3][0][0]),"1470")
        check("math12: one tensor pair matches sub/sup geometry",fmt.Sprint(points(`<math><mmultiscripts><mi>x</mi><mn>1</mn><mn>2</mn></mmultiscripts></math>`)),fmt.Sprint(points(`<math><msubsup><mi>x</mi><mn>1</mn><mn>2</mn></msubsup></math>`)))
        tensor12:=points(`<math><mmultiscripts><mi>x</mi><mn>1</mn><mn>2</mn><mprescripts/><mn>3</mn><mn>4</mn></mmultiscripts></math>`)
        n4_12:=cmap.GlyphFor(mathFont,'4')
        check("math12: tensor prescripts precede the base",fmt.Sprint(len(tensor12[n3])==1&&len(tensor12[n4_12])==1&&tensor12[n3][0][0]<tensor12[3354][0][0]&&tensor12[n4_12][0][0]<tensor12[3354][0][0]&&tensor12[n3][0][2]==1434),"true")
        check("math12: invalid odd tensor scripts fall back to row",fmt.Sprint(points(`<math><mmultiscripts><mi>x</mi><mn>2</mn></mmultiscripts></math>`)),fmt.Sprint(points(`<math><mrow><mi>x</mi><mn scriptlevel=1>2</mn></mrow></math>`)))
        check("math12: phantom preserves the visible box metrics",fmt.Sprint(meta(eng,frame,`<math id=q><mphantom><mi>x</mi></mphantom></math>`)),fmt.Sprint(meta(eng,frame,`<math id=q><mrow><mi>x</mi></mrow></math>`)))
        hidden12:=points(`<math><mphantom><mi>x</mi><mi style="visibility:visible">y</mi></mphantom><mn>2</mn></math>`)
        check("math12: phantom hides paint and allows visible descendants",fmt.Sprint(len(hidden12[3354])==0&&len(hidden12[3355])==1&&len(hidden12[n2])==1),"true")
        check("math12: padded width ascent and descent",fmt.Sprint(meta(eng,frame,`<math id=q><mpadded width="2em" height="1em" depth=".25em"><mi>x</mi></mpadded></math>`)),"[0 4096 2560 2048]")
        pad12:=points(`<math><mpadded width="2em" height="1em" depth=".25em" lspace="1em" voffset=".5em"><mi>x</mi></mpadded><mi>y</mi></math>`)
        check("math12: padded offsets leave declared geometry independent",fmt.Sprint(pad12[3354][0][0]==2048&&pad12[3354][0][1]-pad12[3355][0][1]==-1024),"true")
        check("math12: unsupported legacy padded pseudo-units are ignored",fmt.Sprint(meta(eng,frame,`<math id=q><mpadded width="+1width"><mi>x</mi></mpadded></math>`)),fmt.Sprint(meta(eng,frame,`<math id=q><mpadded><mi>x</mi></mpadded></math>`)))
        choice12:=points(`<math><maction selection=2><mi>x</mi><mi>y</mi></maction></math>`)
        check("math12: maction renders its first child",fmt.Sprint(len(choice12[3354])==1&&len(choice12[3355])==0),"true")
        semantic12:=points(`<math><semantics><mi>x</mi><annotation><mi>y</mi></annotation></semantics></math>`)
        check("math12: semantics suppresses annotation paint",fmt.Sprint(len(semantic12[3354])==1&&len(semantic12[3355])==0),"true")
        error12:=render(`<math><merror><mtext>error</mtext></merror></math>`)
        check("math12: error boxes paint red frame and light yellow background",fmt.Sprint(bytes.Contains(error12,[]byte("0.99609375 0 0 rg"))&&bytes.Contains(error12,[]byte("0.99609375 0.99609375 0.875 rg"))),"true")
        brackets12:=points(`<math><mrow><mo>(</mo><mspace width="1em" height="6em" depth="2em"/><mo>)</mo></mrow></math>`)
        check("math12: vertical assemblies include bottom extenders and top",fmt.Sprint(len(brackets12[4862])==1&&len(brackets12[4861])>1&&len(brackets12[4860])==1&&len(brackets12[4865])==1&&len(brackets12[4864])>1&&len(brackets12[4863])==1),"true")
        arrow12:=points(`<math><mover accent=true><mspace width="8em" height="1em"/><mo>←</mo></mover></math>`)
        check("math12: horizontal assemblies repeat real font extenders",fmt.Sprint(len(arrow12[4814])>1),"true")
        radical12:=points(`<math><msqrt><mspace width="2em" height="8em" depth="2em"/></msqrt></math>`)
        check("math12: tall radicals use all assembly parts",fmt.Sprint(len(radical12[1661])==1&&len(radical12[1664])>1&&len(radical12[1662])==1),"true")
        large12:=points(`<math><mo minsize="6em">(</mo></math>`)
        capped12:=points(`<math><mo minsize="1em" maxsize="1em">(</mo></math>`)
        check("math12: minsize selects assemblies while maxsize limits the target",fmt.Sprint(len(large12[4861])>0&&len(capped12[4861])==0&&len(capped12[1301])==1),"true")
        col12:=points(`<math><mtable><mtr><mtd><mn>111</mn></mtd></mtr><mtr><mtd><mn>1</mn></mtd></mtr></mtable></math>`)
        check("math12: first matrix glyph includes exact Core cell padding",fmt.Sprint(col12[cmap.GlyphFor(mathFont,'1')][0][0]),"819")
        right12:=points(`<math><mtable><mtr><mtd><mn>111</mn></mtd></mtr><mtr><mtd style="text-align:right"><mn>1</mn></mtd></mtr></mtable></math>`)
        n1_12:=cmap.GlyphFor(mathFont,'1')
        check("math12: columns center by default and honor CSS alignment",fmt.Sprint(len(col12[n1_12])==4&&len(right12[n1_12])==4&&col12[n1_12][3][0]==col12[n1_12][1][0]&&right12[n1_12][3][0]==right12[n1_12][2][0]),"true")
        span12:=points(`<math><mtable><mtr><mtd rowspan=2><mn>1</mn></mtd><mtd><mn>2</mn></mtd></mtr><mtr><mtd><mn>3</mn></mtd></mtr></mtable></math>`)
        check("math12: rowspan reserves grid positions",fmt.Sprint(len(span12[n2])==1&&len(span12[n3])==1&&span12[n2][0][0]==span12[n3][0][0]),"true")
        check("math12: Core ignores legacy table frame and spacing attributes",fmt.Sprint(bytes.Equal(render(`<math><mtable><mtr><mtd><mn>1</mn></mtd></mtr></mtable></math>`),render(`<math><mtable frame=solid columnspacing=4em rowspacing=3em><mtr><mtd><mn>1</mn></mtd></mtr></mtable></math>`))),"true")
        check("math12: authored semantics display overrides the UA rule",fmt.Sprint(len(points(`<math><semantics><mi>x</mi><annotation style="display:inline">24</annotation></semantics></math>`)[n2])),"1")
        check("math12: author can reveal an entire phantom",fmt.Sprint(len(points(`<math><mphantom style="visibility:visible"><mi>x</mi></mphantom></math>`)[3354])),"1")
        check("math12: zero-width CSS borders emit no PDF fill paths",fmt.Sprint(bytes.Count(render(`<math><mtable><mtr><mtd><mn>1</mn></mtd></mtr></mtable></math>`),[]byte("\nh\nf\n"))),"0")
        check("math12: authored zero cell padding removes the UA padding",fmt.Sprint(meta(eng,frame,`<math id=q><mtable><mtr><mtd style="padding:0"><mn>1</mn></mtd></mtr></mtable></math>`)),"[0 1014 1309 1182]")
        // A 2px frame adds 4px to each dimension and axis-centers the table.
        plainTable12:=meta(eng,frame,`<math id=q><mtable><mtr><mtd><mn>1</mn></mtd></mtr></mtable></math>`)
        framedTable12:=meta(eng,frame,`<math id=q><mtable style="border:2px solid blue"><mtr><mtd><mn>1</mn></mtd></mtr></mtable></math>`)
        check("math12: CSS table frames contribute border box geometry",fmt.Sprint(framedTable12[1]-plainTable12[1],framedTable12[2]-plainTable12[2]),"256 256")
        check("math12: merror author colors override UA paint",fmt.Sprint(!bytes.Contains(render(`<math><merror style="border:0;background:transparent"><mi>x</mi></merror></math>`),[]byte("0.99609375 0.99609375 0.875 rg"))),"true")
        spacing12:=meta(eng,frame,`<math id=q><mtable style="border-spacing:2px 3px"><mtr><mtd><mn>1</mn></mtd></mtr></mtable></math>`)
        check("math12: CSS table spacing includes both outer edges",fmt.Sprint(spacing12[1]-plainTable12[1],spacing12[2]-plainTable12[2]),"256 384")
        check("math12: embellished fence shares the row stretch constraint",fmt.Sprint(points(`<math><mrow><mo>(</mo></mrow><mspace width="1em" height="6em" depth="2em"/><mo>)</mo></math>`)),fmt.Sprint(brackets12))
        nonstretch12:=points(`<math><mo stretchy=false>(</mo><mspace height="8em"/></math>`)
        check("math12: stretchy false keeps the original glyph",fmt.Sprint(len(nonstretch12[1064])==1&&len(nonstretch12[4861])==0),"true")
        percent12:=points(`<math><mo minsize="200%">(</mo></math>`)
        exactPercent12:=points(`<math><mo minsize="59.71875px">(</mo></math>`)
        check("math12: stretch percentage resolves against natural operator extent",fmt.Sprint(percent12),fmt.Sprint(exactPercent12))
        check("math12: malformed duplicate tensor markers fall back safely",fmt.Sprint(meta(eng,frame,`<math id=q><mmultiscripts><mi>x</mi><mprescripts/><mprescripts/></mmultiscripts></math>`)[0]),"0")
        check("math12: empty tables have zero content width",fmt.Sprint(meta(eng,frame,`<math id=q><mtable/></math>`)[1]),"0")
        check("math12: table aggregate overflow refuses atomically",fmt.Sprint(meta(eng,frame,`<math id=q><mtable><mtr>`+strings.Repeat(`<mtd style="padding:100000px"><mn>1</mn></mtd>`,100)+`</mtr></mtable></math>`)[:2]),"[8 0]")
        cfg.Setting("pdf-ua","yes");tagEng:=nomeapi.New(cfg)
        tagged:=inflated(tagEng.Render(`<html lang=en><title>Math</title>`+frame+`<math aria-label="calibration" alttext="ignored"><mi>x</mi></math>`,nomeapi.Medium{Inline:400*64,FirstRoom:240*64,NextRoom:240*64}))
        check("math10: math owns a Formula structure",fmt.Sprint(bytes.Contains(tagged,[]byte("/S /Formula"))),"true")
        check("math10: authored formula alternative reaches PDF",fmt.Sprint(bytes.Contains(tagged,[]byte("/Alt "+pdfWideText("calibration")))),"true")
        altOnly:=inflated(tagEng.Render(`<html lang=en><title>Math</title>`+frame+`<math alttext="fallback label"><mi>x</mi></math>`,nomeapi.Medium{Inline:400*64,FirstRoom:240*64,NextRoom:240*64}))
        check("math10: alttext is used without aria-label",fmt.Sprint(bytes.Contains(altOnly,[]byte("/Alt "+pdfWideText("fallback label")))),"true")
    }

    // D1160: production CSS images, installed before implementing their paint.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://cssgradient.test/";cfg.Setting("pdf-ua","no");cfg.Setting("conformance","none")
        cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}})
        eng:=nomeapi.New(cfg)
        renderGradient:=func(css string)[]byte{return inflated(eng.Render(`<html lang=en><title>Gradients</title><style>`+fontCSS+`body{margin:0;font:16px A}div{width:200px;height:100px;`+css+`}</style><div>Gradient</div>`,nomeapi.Medium{Inline:240*64,FirstRoom:160*64,NextRoom:160*64}))}
        check("cssgradient: linear background is a native shading",fmt.Sprint(bytes.Contains(renderGradient(`background-image:linear-gradient(to right,red,blue)`),[]byte("/ShadingType 2"))),"true")
        check("cssgradient: radial background is a native shading",fmt.Sprint(bytes.Contains(renderGradient(`background-image:radial-gradient(circle at 25% 75%,red,blue)`),[]byte("/ShadingType 3"))),"true")

        for _,tc:=range []struct{name,css,op string}{
            {"repeating linear","repeating-linear-gradient(45deg,red 0px 8px,blue 8px 16px)","/ShadingType 2"},
            {"repeating radial","repeating-radial-gradient(ellipse at 20% 70%,red 0px 8px,blue 8px 16px)","/ShadingType 3"},
            {"conic","conic-gradient(from 30deg at 30% 60%,red,blue)","/ShadingType 4"},
            {"repeating conic","repeating-conic-gradient(from -.25turn at right 10px bottom 20px,red 0deg 30deg,blue 30deg 60deg)","/ShadingType 4"},
            {"explicit radial ellipse","radial-gradient(ellipse 80px 30px at center,red,blue)","/ShadingType 3"},
            {"outside radial center","radial-gradient(circle farthest-corner at -20px 30px,red,blue)","/ShadingType 3"},
            {"hint","linear-gradient(to right,red,25%,blue)","/FunctionType 3"},
            {"double positions","linear-gradient(red 0% 50%,blue 50% 100%)","/ShadingType 2"},
            {"explicit sRGB","linear-gradient(to right in srgb,red,blue)","/ShadingType 2"},
        }{ pdf:=renderGradient("background-image:"+tc.css);check("cssgradient: "+tc.name,fmt.Sprint(bytes.Contains(pdf,[]byte(tc.op))),"true");check("cssgradient: "+tc.name+" remains vector",fmt.Sprint(bytes.Contains(pdf,[]byte("/Subtype /Image"))),"false") }
        right:=renderGradient("background-image:linear-gradient(to right,red,blue)")
        for _,angle:=range []string{"90deg","100grad",".25turn"}{check("cssgradient: angle unit "+angle,fmt.Sprint(bytes.Equal(right,renderGradient("background-image:linear-gradient("+angle+",red,blue)"))),"true")}
        alpha:=renderGradient("background-image:linear-gradient(to right,red,transparent)")
        check("cssgradient: alpha uses vector soft mask",fmt.Sprint(bytes.Contains(alpha,[]byte("/SMask"))&&bytes.Contains(alpha,[]byte("/DeviceGray"))),"true")
        check("cssgradient: transparent endpoint has red chroma",fmt.Sprint(!bytes.Contains(alpha,[]byte("/C1 [0 0 0 "))),"true")
        layers:=renderGradient("background-image:linear-gradient(red,transparent),radial-gradient(blue,white);background-size:40px 30px,100% 100%;background-position:right 5px bottom 10px,center;background-repeat:repeat,no-repeat;background-origin:content-box;background-clip:padding-box;border:4px solid black;padding:8px")
        check("cssgradient: layers share lattice tiling",fmt.Sprint(bytes.Contains(layers,[]byte("/PatternType 1"))&&bytes.Contains(layers,[]byte("/ShadingType 2"))&&bytes.Contains(layers,[]byte("/ShadingType 3"))),"true")
        contentGradient:=func(body string)[]byte{return inflated(eng.Render(`<html lang=en><title>Images</title><style>`+fontCSS+`body{font:16px A;margin:0}`+body,nomeapi.Medium{Inline:400*64,FirstRoom:300*64,NextRoom:300*64}))}
        generated:=contentGradient(`p::before{content:linear-gradient(red,blue)}p::after{content:radial-gradient(white,blue)}</style><p>Generated images</p>`)
        check("cssgradient: before and after images",fmt.Sprint(bytes.Contains(generated,[]byte("/ShadingType 2"))&&bytes.Contains(generated,[]byte("/ShadingType 3"))),"true")
        marker:=contentGradient(`ul{list-style-image:linear-gradient(to right,red,blue);margin:0 0 0 30px}</style><ul><li>Gradient marker</li></ul>`)
        check("cssgradient: inherited list style image",fmt.Sprint(bytes.Contains(marker,[]byte("/ShadingType 2"))),"true")
        replaced:=contentGradient(`.badge{display:block;width:80px;height:40px;content:conic-gradient(red,blue)}</style><span class=badge>Fallback</span><p>Replaced</p>`)
        check("cssgradient: element content replacement",fmt.Sprint(bytes.Contains(replaced,[]byte("/ShadingType 4"))&&!bytes.Contains(replaced,[]byte("/Subtype /Image"))),"true")
        check("cssgradient: currentColor resolves on its element",fmt.Sprint(bytes.Equal(renderGradient("color:blue;background-image:linear-gradient(currentColor,red)"),renderGradient("color:blue;background-image:linear-gradient(blue,red)"))),"true")
        check("cssgradient: em lengths use element font",fmt.Sprint(bytes.Equal(renderGradient("font-size:20px;background-image:linear-gradient(red 1em,blue 3em)"),renderGradient("font-size:20px;background-image:linear-gradient(red 20px,blue 60px)"))),"true")
        check("cssgradient: sRGB method retains Images 3 output",fmt.Sprint(bytes.Equal(right,renderGradient("background-image:linear-gradient(to right in srgb,red,blue)"))),"true")

        imageSizes:=func(css,body string)string{
          d:=eng.Expand(`<html lang=en><title>Images</title><style>`+fontCSS+`body{font:16px A;margin:0}`+css+`</style>`+body);d.Resolve(eng)
          pr:=eng.Project(d,nomeapi.Medium{Inline:400*64,FirstRoom:300*64,NextRoom:300*64});tape:=port.NewCells();pr.DisplayList(eng,d,0,tape);sizes:=[][2]int32{}
          for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at){if displaylist.DlOp(tape,at)==displaylist.DlImage(){sizes=append(sizes,[2]int32{displaylist.DlImageW(tape,at),displaylist.DlImageH(tape,at)})}};return fmt.Sprint(sizes)
        }
        check("cssgradient: dimensionless marker uses CSS2 one em default",imageSizes(`ul{list-style-image:linear-gradient(red,blue)}`,`<ul><li>Marker</li></ul>`),"[[1024 1024]]")
        check("cssgradient: element replacement keeps explicit image size",imageSizes(`.badge{width:80px;height:40px;content:linear-gradient(red,blue)}`,`<div class=badge></div>`),"[[5120 2560]]")
        check("cssgradient: pseudo replacement keeps its own width and height",imageSizes(`.badge::before{display:block;width:128px;height:72px;content:radial-gradient(red,blue)}`,`<div class=badge></div>`),"[[8192 4608]]")
        conicAlpha:=renderGradient("background-image:conic-gradient(rgba(255,0,0,.2),transparent,rgba(0,128,255,.8))")
        check("cssgradient: conic alpha is a gray mesh soft mask",fmt.Sprint(bytes.Contains(conicAlpha,[]byte("/ShadingType 4"))&&bytes.Contains(conicAlpha,[]byte("/SMask"))&&bytes.Contains(conicAlpha,[]byte("/DeviceGray"))),"true")
        check("cssgradient: background shorthand admits gradients",fmt.Sprint(bytes.Contains(renderGradient("background:linear-gradient(to right,red,blue) center/40px 30px repeat"),[]byte("/ShadingType 2"))),"true")

        check("cssgradient: length percentage calc stop resolves against line",fmt.Sprint(bytes.Equal(renderGradient("background-image:linear-gradient(to right,red calc(50% - 10px),blue)"),renderGradient("background-image:linear-gradient(to right,red 90px,blue)"))),"true")
        check("cssgradient: radial calc position resolves on both axes",fmt.Sprint(bytes.Equal(renderGradient("background-image:radial-gradient(circle at calc(50% - 10px) calc(50% + 5px),red,blue)"),renderGradient("background-image:radial-gradient(circle at 90px 55px,red,blue)"))),"true")
        check("cssgradient: conic angle percentage math",fmt.Sprint(bytes.Equal(renderGradient("background-image:conic-gradient(red calc(25% + 45deg),blue)"),renderGradient("background-image:conic-gradient(red 135deg,blue)"))),"true")
        check("cssgradient: many-turn linear direction",fmt.Sprint(bytes.Equal(renderGradient("background-image:linear-gradient(10000deg,red,blue)"),renderGradient("background-image:linear-gradient(280deg,red,blue)"))),"true")
        check("cssgradient: many-turn conic origin",fmt.Sprint(bytes.Equal(renderGradient("background-image:conic-gradient(from 10000deg,red,blue)"),renderGradient("background-image:conic-gradient(from 280deg,red,blue)"))),"true")

        check("cssgradient: image-set gradient candidate",fmt.Sprint(bytes.Contains(renderGradient("background-image:image-set(linear-gradient(red,blue) 1x,radial-gradient(white,blue) 2x)"),[]byte("/ShadingType 2"))),"true")
        check("cssgradient: image-set pseudo candidate",fmt.Sprint(bytes.Contains(contentGradient(`p::before{content:image-set(linear-gradient(red,blue) 1x,radial-gradient(red,blue) 2x)}</style><p>Choice</p>`),[]byte("/ShadingType 2"))),"true")
        check("cssgradient: length cannot enter angle-percentage math",fmt.Sprint(bytes.Contains(renderGradient("background-image:conic-gradient(red calc(25% + 45px),blue)"),[]byte("/ShadingType 4"))),"false")
        check("cssgradient: angle direction cannot use percentage math",fmt.Sprint(bytes.Contains(renderGradient("background-image:linear-gradient(calc(25% + 45deg),red,blue)"),[]byte("/ShadingType 2"))),"false")

    }

    // D1169: CSS2.2 8.4/9.4.2/10.8 and Break3 5.4: ordinary inline boxes.
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://inline.test/";cfg.Setting("pdf-ua","no");cfg.Setting("conformance","none")
        cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}})
        eng:=nomeapi.New(cfg)
        tapes:=func(css,body string,width,room int32)[]*port.Cells{
          d:=eng.Expand(`<html lang=en><title>Inline boxes</title><style>`+fontCSS+`body{margin:0;font:16px/32px A}p{margin:0;orphans:1;widows:1}span{`+css+`}</style>`+body);d.Resolve(eng)
          pr:=eng.Project(d,nomeapi.Medium{Inline:width*64,FirstRoom:room*64,NextRoom:room*64});out:=[]*port.Cells{}
          for pg:=int32(0);pg<pr.Pages();pg++{t:=port.NewCells();pr.DisplayList(eng,d,pg,t);out=append(out,t)};return out
        }
        ops:=func(ts []*port.Cells,op int32)int{n:=0;for _,t:=range ts{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==op{n++}}};return n}
        firstX:=func(ts []*port.Cells)int32{for _,t:=range ts{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlGlyphs()&&displaylist.DlGlyphCount(t,at)>0{return displaylist.DlGlyphX(t,at,0)}}};return -999999}
        plain:=`<p><span>Badge</span></p>`
        check("inlinebox: ordinary span paints background",fmt.Sprint(ops(tapes("background:#ff0",plain,240,200),displaylist.DlFill())),"1")
        check("inlinebox: ordinary span paints all border sides",fmt.Sprint(ops(tapes("border:2px solid red",plain,240,200),displaylist.DlFill())),"4")
        // Six CSS pixels: 4px padding + 2px border, with vertical edges
        // excluded from line-height (CSS2.2 10.8.1).
        check("inlinebox: padding and border reserve inline start",fmt.Sprint(firstX(tapes("padding:2px 4px;border:2px solid red",plain,240,200))-firstX(tapes("",plain,240,200))),"384")
        check("inlinebox: margins reserve additional start space",fmt.Sprint(firstX(tapes("margin-left:7px;padding-left:4px",plain,240,200))-firstX(tapes("",plain,240,200))),"704")
        check("inlinebox: cancelling margins retain the padding geometry",fmt.Sprint(firstX(tapes("padding-left:4px;margin-left:-4px",plain,240,200))-firstX(tapes("",plain,240,200))),"0")
        check("inlinebox: empty padded inline reserves space",fmt.Sprint(firstX(tapes("padding:0 4px",`<p><span></span>After</p>`,240,200))-firstX(tapes("",`<p>After</p>`,240,200))),"512")
        rounded:=tapes("background:#ff0;padding:2px 4px;border-radius:3px",plain,240,200);curve:=false
        for _,t:=range rounded{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill(){q:=displaylist.DlFillPathAt(t,at);curve=port.CellsAt(t,q+1)>4}}}
        check("inlinebox: radius rounds inline background",fmt.Sprint(curve),"true")
        wraps:=`<p><span>North depot South depot West depot East depot</span></p>`
        check("inlinebox: wrapped slice has per-line backgrounds",fmt.Sprint(ops(tapes("background:#ff0",wraps,110,200),displaylist.DlFill())>=3),"true")
        check("inlinebox: wrapped clone has per-line backgrounds",fmt.Sprint(ops(tapes("background:#ff0;padding:0 6px;box-decoration-break:clone",wraps,110,200),displaylist.DlFill())>=3),"true")
        pages:=tapes("background:#ff0;border:2px solid red;padding:2px 4px",wraps,110,32)
        check("inlinebox: each accepted page paints its inline fragment",fmt.Sprint(len(pages)>=3&&ops(pages,displaylist.DlFill())>=len(pages)),"true")
        check("inlinebox: opacity opens one group per page",fmt.Sprint(ops(tapes("opacity:.5;background:#ff0",plain,240,200),displaylist.DlGroup())),"1")
        check("inlinebox: wrapped opacity uses one page group",fmt.Sprint(ops(tapes("opacity:.5;background:#ff0",wraps,110,200),displaylist.DlGroup())),"1")
        check("inlinebox: nested opacity keeps both scopes",fmt.Sprint(ops(tapes("opacity:.5;background:#ff0",`<p><span>North <span>depot</span></span></p>`,240,200),displaylist.DlGroup())),"2")
        check("inlinebox: opacity without decoration still has placement",fmt.Sprint(ops(tapes("opacity:.5",plain,240,200),displaylist.DlGroup())),"1")
        check("inlinebox: letter spacing does not widen hidden edges",fmt.Sprint(firstX(tapes("padding:2px 4px;border:2px solid red;letter-spacing:2px",plain,240,200))-firstX(tapes("letter-spacing:2px",plain,240,200))),"384")
        scoped:=tapes("opacity:.5;background:#ff0",`<p>Before <span>Badge</span> After</p>`,240,200);depth:=0;scopedFill:=0;scopedText:=0;alpha:=int32(-1)
        for _,t:=range scoped{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){op:=displaylist.DlOp(t,at);if op==displaylist.DlGroup(){depth++;alpha=displaylist.DlGroupAlpha(t,at)};if depth>0&&op==displaylist.DlFill(){scopedFill++};if depth>0&&op==displaylist.DlGlyphs(){scopedText++};if op==displaylist.DlUngroup(){depth--}}}
        check("inlinebox: opacity encloses decoration and text once",fmt.Sprint(alpha,scopedFill,scopedText,depth),"128 1 1 0")
        lineXs:=func(ts []*port.Cells)[]int32{xs:=[]int32{};for _,t:=range ts{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlGlyphs()&&displaylist.DlGlyphCount(t,at)>0{xs=append(xs,displaylist.DlGlyphX(t,at,0))}}};return xs}
        // Liberation Sans Bold: AA = 2*1479*16/2048 px, space=569*16/2048.
        // Two words plus first slice padding fit 60px; cloned end padding
        // is painted after fitting. Continuation starts reserve 8px of line room.
        short:=`<p><span>AA AA AA</span></p>`
        check("inlinebox: slice reserves only source end edges",fmt.Sprint(lineXs(tapes("padding:0 8px",short,60,200))),"[512 0]")
        check("inlinebox: clone reserves its continuation start edge",fmt.Sprint(lineXs(tapes("padding:0 8px;box-decoration-break:clone",short,60,200))),"[512 512]")
        check("inlinebox: clone source end can require another continuation",fmt.Sprint(lineXs(tapes("padding:0 8px;box-decoration-break:clone",`<p><span>AA AA AA AA</span></p>`,60,200))),"[512 512 512]")
        check("inlinebox: clone continues its start edge on each page",fmt.Sprint(lineXs(tapes("padding:0 8px;box-decoration-break:clone",short,60,32))),"[512 512]")
        sliceTape:=tapes("background:#ff0;border:2px solid red;border-radius:3px",wraps,110,200)
        cloneTape:=tapes("background:#ff0;border:2px solid red;border-radius:3px;box-decoration-break:clone",wraps,110,200)
        check("inlinebox: slice decoration clips the joined strip",fmt.Sprint(ops(sliceTape,displaylist.DlClipPush())>=3),"true")
        check("inlinebox: clone decoration has independent rounded boxes",fmt.Sprint(ops(cloneTape,displaylist.DlClipPush())),"0")
        firstFillY:=func(ts []*port.Cells)int32{for _,t:=range ts{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill(){return port.CellsAt(t,displaylist.DlFillPathAt(t,at)+3)}}};return -999999}
        // The 16px inline line-height fits inside the 32px paragraph strut
        // after a 6px raise. CSS2.2 10.8.1 therefore moves its content box
        // up384 LayoutUnits while leaving the paragraph baseline unchanged.
        for _,body:=range []string{plain,`<p><span><em style="font-size:12px">Badge</em></span></p>`}{
          check("inlinebox: source inline baseline follows vertical alignment "+body,fmt.Sprint(firstFillY(tapes("background:#ff0;line-height:16px;vertical-align:6px",body,240,200))-firstFillY(tapes("background:#ff0;line-height:16px",body,240,200))),"-384")
        }
        outset:=tapes("border:2px solid red;border-image:linear-gradient(red,blue) 25% / 2px / 3px",wraps,110,200);minClipX:=int32(999999)
        for _,t:=range outset{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlClipPush(){x:=port.CellsAt(t,displaylist.DlClipPathAt(t,at)+2);if x<minClipX{minClipX=x}}}}
        check("inlinebox: image-border slice retains its three-pixel outset",fmt.Sprint(minClipX),"-192")
        check("inlinebox: visibility hidden suppresses inline decoration",fmt.Sprint(ops(tapes("visibility:hidden;background:#ff0;border:2px solid",plain,240,200),displaylist.DlFill())),"0")
    }

    // D1163: CSS Backgrounds 3 border images (spec checked 2026-10-23).
    {
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://borderimage.test/";cfg.Setting("pdf-ua","no");cfg.Setting("conformance","none")
        cfg.Resolver("https",func(u string)resources.Outcome{
          if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}}
          if strings.HasSuffix(u,"zero.svg"){return resources.Outcome{Kind:resources.Found,Bytes:[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="0" height="60"><rect width="60" height="60" fill="red"/></svg>`)}}
          if strings.HasSuffix(u,"frame.svg"){return resources.Outcome{Kind:resources.Found,Bytes:[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="60" height="60"><rect width="60" height="60" fill="red"/><rect x="20" y="20" width="20" height="20" fill="blue"/></svg>`)}}
          if strings.HasSuffix(u,"frame.png"){b,e:=os.ReadFile(filepath.Join(os.Args[1],"..","acceptance","assets","borderimage","frame.png"));if e==nil{return resources.Outcome{Kind:resources.Found,Bytes:b}}}
          return resources.Outcome{Kind:resources.Absent}
        })
        eng:=nomeapi.New(cfg)
        borderPDF:=func(css string)[]byte{return inflated(eng.Render(`<html lang=en><title>Border images</title><style>`+fontCSS+`body{margin:0;font:16px A}div{width:120px;height:60px;border:10px solid black;`+css+`}</style><div></div>`,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64}))}
        for _,source:=range []string{"url(frame.svg)","linear-gradient(to right,red,blue)","radial-gradient(red,blue)","conic-gradient(red,blue)"}{
          pdf:=borderPDF("border-image-source:"+source+";border-image-slice:20")
          check("borderimage: vector source "+source,fmt.Sprint(bytes.Contains(pdf,[]byte("/Subtype /Form"))&&bytes.Contains(pdf,[]byte("/PatternType 1"))),"true")
          check("borderimage: no rasterization "+source,fmt.Sprint(bytes.Contains(pdf,[]byte("/Subtype /Image"))),"false")
        }
        base:="border-image-source:url(frame.svg);border-image-slice:20;"
        check("borderimage: eight regions omit center",fmt.Sprint(bytes.Count(borderPDF(base),[]byte("/PatternType 1"))),"8")
        check("borderimage: fill adds center",fmt.Sprint(bytes.Count(borderPDF(base+"border-image-slice:20 fill"),[]byte("/PatternType 1"))),"9")
        check("borderimage: radius leaves border image square",fmt.Sprint(bytes.Equal(borderPDF(base),borderPDF(base+"border-radius:30px"))),"true")
        check("borderimage: unavailable source retains ordinary border",fmt.Sprint(bytes.Equal(borderPDF("border-image-source:url(absent.svg)"),borderPDF(""))),"true")
        check("borderimage: zero-sized source retains ordinary border",fmt.Sprint(bytes.Equal(borderPDF("border-image-source:url(zero.svg)"),borderPDF(""))),"true")
        check("borderimage: shorthand reaches painter",fmt.Sprint(bytes.Contains(borderPDF("border-image:url(frame.svg) 20 / 10px / 3px round space"),[]byte("/PatternType 1"))),"true")

        // §5.2/5.3: 60px source, cuts20, 120x60 content +10px
        // borders => 140x80 border area, 120x60 middle region.
        borderTiles:=func(css,body string,room int32)[][][]int32{
          d:=eng.Expand(`<html lang=en><title>Border geometry</title><style>`+fontCSS+`body{margin:0;font:16px A}div{width:120px;border:10px solid black;`+css+`}</style>`+body);d.Resolve(eng)
          pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:room,NextRoom:room});pages:=[][][]int32{}
          for pg:=int32(0);pg<pr.Pages();pg++{tape:=port.NewCells();pr.DisplayList(eng,d,pg,tape);tiles:=[][]int32{}
            for at:=int32(0);at<port.CellsLen(tape);at=displaylist.DlNext(tape,at){if displaylist.DlOp(tape,at)==displaylist.DlCropTile(){args:=[]int32{};for k:=int32(0);k<17;k++{args=append(args,displaylist.DlArg(tape,at,k))};tiles=append(tiles,args)}};pages=append(pages,tiles)
          };return pages
        }
        corner:=func(css string)string{pages:=borderTiles(base+"height:60px;"+css,`<div></div>`,200*64);if len(pages)==0||len(pages[0])==0{return "missing"};v:=pages[0][0];return fmt.Sprint(v[1:7])}
        check("borderimage: border-box corner geometry",corner(""),"[0 0 640 640 640 640]")
        check("borderimage: four numeric width multipliers",corner("border-image-width:1 2 3 4"),"[0 0 2560 640 2560 640]")
        check("borderimage: percentages refer to expanded image area",corner("border-image-width:10%;border-image-outset:10px"),"[-640 -640 1024 640 1024 640]")
        check("borderimage: auto uses natural slice dimensions",corner("border-image-width:auto"),"[0 0 1280 1280 1280 1280]")
        check("borderimage: lengths independent of border multipliers",corner("border-image-width:3px 5px"),"[0 0 320 192 320 192]")
        check("borderimage: width overlap reduces all sides",corner("border-image-width:100px"),"[0 0 2560 2560 2560 2560]")
        check("borderimage: numeric outset multiplies computed border",corner("border-image-outset:2"),"[-1280 -1280 640 640 640 640]")
        check("borderimage: equivalent number and percentage cuts",fmt.Sprint(bytes.Equal(borderPDF(base),borderPDF(base+"border-image-slice:33.333333%"))),"true")
        check("borderimage: cuts may overlap without shrinking",fmt.Sprint(bytes.Count(borderPDF(base+"border-image-slice:70% fill"),[]byte("/PatternType 1"))),"4")
        check("borderimage: raster slices tile original XObject",fmt.Sprint(bytes.Count(borderPDF("border-image:url(frame.png) 20"),[]byte("/Subtype /Image"))),"1")
        check("borderimage: raster slicing creates no vector Form",fmt.Sprint(bytes.Count(borderPDF("border-image:url(frame.png) 20"),[]byte("/Subtype /Form"))),"0")
        check("borderimage: gradient auto width falls back to border",fmt.Sprint(borderTiles("height:60px;border-image:linear-gradient(red,blue) 25% / auto",`<div></div>`,200*64)[0][0][3:5]),"[640 640]")
        check("borderimage: border shorthand resets image",fmt.Sprint(bytes.Equal(borderPDF(base+"border:10px solid black"),borderPDF(""))),"true")
        inheritedBorder:=eng.Expand(`<style>.parent{border-image:url(frame.svg) 20}.child{border:inherit}</style><div class=parent id=parent><div class=child id=child></div></div>`);inheritedBorder.Resolve(eng)
        check("borderimage: inherited border preserves computed source",inheritedBorder.Value(byID(inheritedBorder,"parent"),"border-image-source")+" | "+inheritedBorder.Value(byID(inheritedBorder,"child"),"border-image-source"),"url(frame.svg) | url(frame.svg)")
        inheritedWidth,inheritedHeight,inheritedOK:=inheritedBorder.ImageIn(byID(inheritedBorder,"child"),"border-image-source",0)
        check("borderimage: CSS-wide border includes reset-only image source",fmt.Sprintf("%d %d %v",inheritedWidth,inheritedHeight,inheritedOK),"60 60 true")
        check("borderimage: hidden source emits no slices",fmt.Sprint(len(borderTiles(base+"height:60px;visibility:hidden;border-image-width:12px",`<div></div>`,200*64)[0])),"0")
        check("borderimage: zero slices can still fill",fmt.Sprint(bytes.Count(borderPDF(base+"border-image-slice:0 fill;border-image-width:0"),[]byte("/PatternType 1"))),"1")
        check("borderimage: alpha gradient retains vector mask",fmt.Sprint(bytes.Contains(borderPDF("border-image:linear-gradient(red,transparent) 25%"),[]byte("/SMask"))),"true")
        check("borderimage: image-set candidate reaches slices",fmt.Sprint(bytes.Count(borderPDF("border-image-source:image-set(url(frame.svg) 1x);border-image-slice:20"),[]byte("/PatternType 1"))),"8")
        check("borderimage: wrapping inline has slice placements",fmt.Sprint(len(borderTiles("",`<p style="margin:0;width:120px"><span style="border:4px solid;border-image:linear-gradient(red,blue) 25%;line-height:30px">Border image inline wraps across three text lines</span></p>`,200*64)[0])>0),"true")
        tableBorderPDF:=func(mode,cellstyle,content string)[]byte{return inflated(eng.Render(`<html lang=en><title>Table border images</title><style>`+fontCSS+`body{font:16px A;margin:0}table{border-collapse:`+mode+`}td{width:80px;height:40px;border:10px solid black;border-image:url(frame.svg) 20 / 12px;`+cellstyle+`}</style><table><tr><td>`+content+`</td></tr></table>`,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64}))}
        check("borderimage: separated table cell uses image",fmt.Sprint(bytes.Count(tableBorderPDF("separate","","Frame"),[]byte("/PatternType 1"))),"8")
        check("borderimage: collapsed table cell retains conflict edges",fmt.Sprint(bytes.Count(tableBorderPDF("collapse","","Frame"),[]byte("/PatternType 1"))),"0")
        check("borderimage: collapse applicability follows owning table",fmt.Sprint(bytes.Count(tableBorderPDF("separate","border-collapse:collapse","Frame"),[]byte("/PatternType 1"))),"8")
        check("borderimage: empty-cells hide suppresses image decoration",fmt.Sprint(bytes.Count(tableBorderPDF("separate","empty-cells:hide",""),[]byte("/PatternType 1"))),"0")
        check("borderimage: nonempty hidden-cell mode keeps image",fmt.Sprint(bytes.Count(tableBorderPDF("separate","empty-cells:hide","Frame"),[]byte("/PatternType 1"))),"8")
        // Page fragments: slice uses one source viewport; clone makes each
        // fragment's own decoration. Four 30px child blocks force two pages.
        for _,decoration:=range []string{"slice","clone"}{
          pages:=borderTiles("border-image:linear-gradient(red,blue) 25% / 10px;box-decoration-break:"+decoration,`<div><p style="height:30px;margin:0"></p><p style="height:30px;margin:0"></p><p style="height:30px;margin:0"></p><p style="height:30px;margin:0"></p></div>`,100*64)
          viewports:=[]int32{};for _,page:=range pages{if len(page)>0{viewports=append(viewports,page[0][12])}}
          // D1216: under clone the third 30px child fills the 20px left on
          // page one (css-break-3 5.3), so that fragment is the whole 100px
          // page and the second is the 60px rest.
          want:="[8960 8960]";if decoration=="clone"{want="[6400 3840]"}
          check("borderimage: page decoration "+decoration,fmt.Sprint(viewports),want)
        }
        tagCfg:=nomeapi.NewConfig();tagCfg.BaseURL="https://borderimage.test/";tagCfg.Setting("pdf-ua","yes");tagCfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}})
        tagPDF:=inflated(nomeapi.New(tagCfg).Render(`<html lang=en><title>Artifact frames</title><style>`+fontCSS+`body{font:16px A}div{width:100px;height:60px;border:10px solid;border-image:linear-gradient(red,blue) 25%}</style><div></div>`,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64}))
        check("borderimage: decorative tiles are tagged artifacts",fmt.Sprint(bytes.Count(tagPDF,[]byte("/Artifact BMC"))>=8&&!bytes.Contains(tagPDF,[]byte("/S /Figure"))),"true")
    }

	// D1171: CSS Fonts3 6/7.2 selects feature values before production
	// shaping. Expectations are pinned independent HB + sfnt/LU arithmetic,
	// cross-checked against Chrome through the acceptance harness.
	{
		var ref struct { Cases []struct { Name, CSS, Text, Font string; Expected [][4]int32 } }
		raw,err:=os.ReadFile(filepath.Join(os.Args[1],"..","fontfeatures","cases.json"));if err!=nil{panic(err)}
		if err=json.Unmarshal(raw,&ref);err!=nil{panic(err)}
		fonts:=map[string][]byte{}
		for _,name:=range []string{"InvoiceSerif.ttf","FeatureControls.ttf","LegacyControls.ttf","LegacyClassControls.ttf","NotoSansArabicSubset.ttf","LiberationSansBold.ttf"}{fonts[name],err=os.ReadFile(filepath.Join(os.Args[1],"..","fonts",name));if err!=nil{panic(err)}}
		cfg:=nomeapi.NewConfig();cfg.BaseURL="https://features.example/"
		cfg.Resolver("https",func(u string)resources.Outcome{for name,data:=range fonts{if strings.HasSuffix(u,"/"+name){return resources.Outcome{Kind:resources.Found,Bytes:data}}};return resources.Outcome{Kind:resources.Absent}})
		eng:=nomeapi.New(cfg)
		plan:=func(font,css,body,faceExtra string)[][4]int32{
			d:=eng.Expand(`<html lang=en><style>@font-face{font-family:F;src:url(`+font+`);`+faceExtra+`}body{margin:0;font:16px/32px F}p{margin:0;`+css+`}</style><p>`+body+`</p>`);d.Resolve(eng)
			pr:=eng.Project(d,nomeapi.Medium{Inline:600*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);out:=[][4]int32{}
			for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if (displaylist.DlOp(t,at)==displaylist.DlGlyphs() || displaylist.DlOp(t,at)==29){for i:=int32(0);i<displaylist.DlGlyphCount(t,at);i++{out=append(out,[4]int32{displaylist.DlGlyphId(t,at,i),displaylist.DlGlyphSize(t,at),displaylist.DlGlyphX(t,at,i),displaylist.DlGlyphY(t,at,i)})}}};return out
		}
		baseY:=map[string]int32{}
		for name:=range fonts{sample:="A";if strings.Contains(name,"Arabic"){sample="ا"};baseY[name]=plan(name,"",sample,"")[0][3]}
		for _,tc:=range ref.Cases{
			got:=plan(tc.Font,tc.CSS,tc.Text,"");for i:=range got{got[i][3]-=baseY[tc.Font]}
			check("CSS font features: "+tc.Name,fmt.Sprint(got),fmt.Sprint(tc.Expected))
		}
        clusterDoc:=eng.Expand(`<html lang=en><style>@font-face{font-family:F;src:url(FeatureControls.ttf)}body{margin:0;font:16px/32px F}p{margin:0;font-variant-caps:small-caps}</style><p>straße</p>`);clusterDoc.Resolve(eng)
        clusterProjection:=eng.Project(clusterDoc,nomeapi.Medium{Inline:600*64,FirstRoom:200*64,NextRoom:200*64});clusterTape:=port.NewCells();clusterProjection.DisplayList(eng,clusterDoc,0,clusterTape)
        clusterGroups:=[]int32{}
        for clusterAt:=int32(0);clusterAt<port.CellsLen(clusterTape);clusterAt=displaylist.DlNext(clusterTape,clusterAt){if displaylist.DlOp(clusterTape,clusterAt)==29 && displaylist.DlArg(clusterTape,clusterAt,4+3*displaylist.DlGlyphCount(clusterTape,clusterAt))==1 && port.CellsAt(clusterTape,clusterAt+7+3*displaylist.DlGlyphCount(clusterTape,clusterAt))==223{clusterGroups=append(clusterGroups,displaylist.DlGlyphCount(clusterTape,clusterAt))}}
        check("CSS font features: expanded character has one shared logical span",fmt.Sprint(clusterGroups),"[2]")

		// Repeated identical source words in one paragraph must retain the
		// VALUE in their cache key, and identical styles across boxes join.
		got:=plan("FeatureControls.ttf","",`<span style='font-feature-settings:"salt" 1'>Q</span><span style='font-feature-settings:"salt" 2'>Q</span><span style='font-feature-settings:"salt" 1'>Q</span>`,"")
		ids:=[]int32{};for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: cached alternates keep distinct values",fmt.Sprint(ids),"[51 52 51]")
		got=plan("FeatureControls.ttf",`font-feature-settings:"liga" on`,`<span>f</span><span>i</span>`,"");ids=nil;for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: identical inherited styles retain a cross-box ligature",fmt.Sprint(ids),"[78]")
		got=plan("FeatureControls.ttf",`font-feature-settings:"liga" on`,`<span>f</span><span style="font-size:24px">i</span>`,"");ids=nil;for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: changed size breaks shaping run",fmt.Sprint(ids),"[71 74]")
		got=plan("InvoiceSerif.ttf","","1188",`font-feature-settings:"tnum"`);ids=nil;for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: face descriptor selects defaults",fmt.Sprint(ids),"[429 429 436 436]")
		got=plan("InvoiceSerif.ttf","font-variant-numeric:proportional-nums","1188",`font-feature-settings:"tnum"`);ids=nil;for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: variant overrides descriptor",fmt.Sprint(ids),"[440 440 447 447]")
		got=plan("InvoiceSerif.ttf",`font-feature-settings:"tnum" off`,"1188",`font-feature-settings:"tnum"`);ids=nil;for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: low-level property overrides descriptor",fmt.Sprint(ids),"[440 440 447 447]")
		got=plan("FeatureControls.ttf","letter-spacing:1px","fi","");ids=nil;for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: letter spacing suppresses common ligatures",fmt.Sprint(ids),"[71 74]")
		got=plan("FeatureControls.ttf",`letter-spacing:1px;font-feature-settings:"liga" on`,"fi","");ids=nil;for _,g:=range got{ids=append(ids,g[0])}
		check("CSS font features: low-level settings follow letter spacing",fmt.Sprint(ids),"[78]")
        got=plan("FeatureControls.ttf",`font-feature-settings:"liga" on`,`<span style='font-variant-numeric:tabular-nums lining-nums'>f</span><span style='font-variant-numeric:lining-nums tabular-nums'>i</span>`,"");ids=nil;for _,g:=range got{ids=append(ids,g[0])}
        check("CSS font features: equivalent keyword order retains cross-box ligature",fmt.Sprint(ids),"[78]")

        idsOf:=func(font,css,body,desc string)string{g:=plan(font,css,body,desc);v:=[]int32{};for _,x:=range g{v=append(v,x[0])};return fmt.Sprint(v)}
        check("CSS font features: last valid normal descriptor clears defaults",idsOf("InvoiceSerif.ttf","","1188",`font-feature-settings:"tnum";font-feature-settings:normal`),"[440 440 447 447]")
        check("CSS font features: invalid descriptor preserves previous valid setting",idsOf("InvoiceSerif.ttf","","1188",`font-feature-settings:"tnum";font-feature-settings:"silly" off`),"[429 429 436 436]")
        check("CSS font features: important descriptor is ignored",idsOf("InvoiceSerif.ttf","","1188",`font-feature-settings:"tnum" !important`),"[440 440 447 447]")
        check("CSS font features: descriptor names decode escapes",idsOf("InvoiceSerif.ttf","","1188",`font-feature-\73 ettings:"tnum"`),"[429 429 436 436]")
        check("CSS font features: variant shorthand retains low level settings",idsOf("InvoiceSerif.ttf",`font-feature-settings:"tnum";font-variant:none`,"1188",""),"[429 429 436 436]")
        check("CSS font features: inherited variants can reset on a child",idsOf("InvoiceSerif.ttf",`font-variant-numeric:tabular-nums`,`<span>1</span><span style="font-variant-numeric:normal">1</span>`,""),"[429 440]")
        check("CSS font features: invalid computed feature map inherits",idsOf("InvoiceSerif.ttf",`font-feature-settings:"tnum"`,`<span style='--v:"silly";font-feature-settings:var(--v)'>1188</span>`,""),"[429 429 436 436]")
        check("CSS font features: last valid descriptor value wins",idsOf("InvoiceSerif.ttf","","1188",`font-feature-settings:"tnum";font-feature-settings:"tnum" off`),"[440 440 447 447]")
        check("CSS font features: normal property retains face defaults",idsOf("InvoiceSerif.ttf",`font-feature-settings:normal`,"1188",`font-feature-settings:"tnum"`),"[429 429 436 436]")

		reset:=eng.Expand(`<style>p{font-kerning:none;font-feature-settings:"tnum";font:16px F}</style><p id=features>Reset</p>`)
		check("CSS font features: font shorthand resets kerning",reset.Value(byID(reset,"features"),"font-kerning"),"auto")
		check("CSS font features: font shorthand resets feature settings",reset.Value(byID(reset,"features"),"font-feature-settings"),"normal")
		invalid:=eng.Expand(`<style>p{font-feature-settings:"tnum";font-feature-settings:"silly" off}</style><p id=features>Invalid</p>`)
		check("CSS font features: invalid tags preserve previous valid declaration",invalid.Value(byID(invalid,"features"),"font-feature-settings"),`"tnum"`)
	}


    // D1173: Transforms1 §§2–6,9,14: ratios Q16, translations LU.
    // Independent matrices and Chrome observations: transforminput/reference.json.
    {
      cfg:=nomeapi.NewConfig();cfg.BaseURL="https://transforms.test/"
      cfg.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Absent}})
      eng:=nomeapi.New(cfg)
      frame:=`<html lang=en><title>Transforms</title><style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:16px A}p{margin:0}</style>`
      matrices:=func(css,tag string)string{
        d:=eng.Expand(frame+`<`+tag+` style="display:block;width:100px;height:40px;background:red;`+css+`"></`+tag+`>`);d.Resolve(eng)
        pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t)
        seen:=map[string]bool{};v:=[]string{};for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlTransform(){m:=[]int32{};for k:=int32(0);k<6;k++{v:=displaylist.DlArg(t,at,k);if k>=4{v/=16};m=append(m,v)};key:=fmt.Sprint(m);if !seen[key]{v=append(v,key);seen[key]=true}}};return strings.Join(v," | ")
      }
      for _,r:=range []struct{name,css,want string}{
        {"none","transform:none",""},
        {"translate","transform:translate(12px,7px)","[65536 0 0 65536 768 448]"},
        {"translate axes","transform:translateX(12px) translateY(7px)","[65536 0 0 65536 768 448]"},
        {"percent translate","transform:translate(50%,25%)","[65536 0 0 65536 3200 640]"},
        {"scale center","transform:scale(2)","[131072 0 0 131072 -3200 -1280]"},
        {"scale axes","transform:scaleX(2) scaleY(3);transform-origin:0 0","[131072 0 0 196608 0 0]"},
        {"rotate clockwise","transform:rotate(90deg);transform-origin:0 0","[0 65536 -65536 0 0 0]"},
        {"rotate turn","transform:rotate(.25turn);transform-origin:0 0","[0 65536 -65536 0 0 0]"},
        {"skewX","transform:skewX(45deg);transform-origin:0 0","[65536 0 65536 65536 0 0]"},
        {"skewY","transform:skewY(45deg);transform-origin:0 0","[65536 65536 0 65536 0 0]"},
        {"skew pair","transform:skew(45deg,-45deg);transform-origin:0 0","[65536 -65536 65536 65536 0 0]"},
        {"matrix","transform:matrix(1,2,3,4,5,6);transform-origin:0 0","[65536 131072 196608 262144 320 384]"},
        {"list order","transform:translate(10px,20px) scale(2);transform-origin:0 0","[131072 0 0 131072 640 1280]"},
        {"reversed list","transform:scale(2) translate(10px,20px);transform-origin:0 0","[131072 0 0 131072 1280 2560]"},
        {"keyword origin","transform:scale(2);transform-origin:right bottom","[131072 0 0 131072 -6400 -2560]"},
        {"reversed keyword origin","transform:scale(2);transform-origin:bottom right","[131072 0 0 131072 -6400 -2560]"},
        {"single origin","transform:scale(2);transform-origin:left","[131072 0 0 131072 0 -1280]"},
        {"calc origin","transform:scale(2);transform-origin:calc(50% + 2px) 25%","[131072 0 0 131072 -3328 -640]"},
        {"relative length","font-size:20px;transform:translate(calc(1em + 10%),2px)","[65536 0 0 65536 1920 128]"},
        {"nested math translation","font-size:20px;transform:translate(calc((1em + 10%) * 2),2px)","[65536 0 0 65536 3840 128]"},
        {"nested math origin","transform:scale(2);transform-origin:calc((50% + 2px) * 1) 25%","[131072 0 0 131072 -3328 -640]"},
        {"content reference","padding:10px;border:2px solid;transform-box:content-box;transform:translate(100%,100%)","[65536 0 0 65536 6400 2560]"},
        {"border reference","padding:10px;border:2px solid;transform-box:border-box;transform:translate(100%,100%)","[65536 0 0 65536 7936 4096]"},
        {"fill mapping","padding:10px;transform-box:fill-box;transform:scale(2);transform-origin:0 0","[131072 0 0 131072 -640 -640]"},
        {"identity establishes effect","transform:translate(0)","[65536 0 0 65536 0 0]"},
        {"3d translate flattened","transform:translate3d(10px,20px,30px)","[65536 0 0 65536 640 1280]"},
        {"3d scale flattened","transform:scale3d(2,3,4);transform-origin:0 0","[131072 0 0 196608 0 0]"},
        {"rotateX flattened","transform:rotateX(60deg);transform-origin:0 0","[65536 0 0 32768 0 0]"},
        {"matrix3d projected","transform:matrix3d(2,0,0,0,0,3,0,0,0,0,1,0,5,6,7,1);transform-origin:0 0","[131072 0 0 196608 320 384]"},
        {"perspective ignored","transform:perspective(100px) translateZ(20px)","[65536 0 0 65536 0 0]"},
      }{check("HTML transforms: "+r.name,matrices(r.css,"div"),r.want)}
      for _,tag:=range []string{"span","img","svg","table"}{check("HTML transforms: layout box "+tag,matrices("transform:translate(12px,7px)",tag),"[65536 0 0 65536 768 448]")}
      painted:=func(css,body string,room int32)string{
        d:=eng.Expand(frame+`<style>`+css+`</style>`+body);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:room,NextRoom:room})
        out:=[]string{}
        for pg:=int32(0);pg<pr.Pages();pg++{t:=port.NewCells();pr.DisplayList(eng,d,pg,t);ctm:=[6]float64{1,0,0,1,0,0};stack:=[][6]float64{}
          for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){op:=displaylist.DlOp(t,at)
            if op==displaylist.DlTransform(){stack=append(stack,ctm);m:=[6]float64{};for k:=int32(0);k<6;k++{m[k]=float64(displaylist.DlArg(t,at,k));if k<4{m[k]/=65536}else{m[k]/=16}}
              c:=ctm;ctm=[6]float64{c[0]*m[0]+c[2]*m[1],c[1]*m[0]+c[3]*m[1],c[0]*m[2]+c[2]*m[3],c[1]*m[2]+c[3]*m[3],c[0]*m[4]+c[2]*m[5]+c[4],c[1]*m[4]+c[3]*m[5]+c[5]}
            }
            if op==displaylist.DlClipPush()||op==displaylist.DlCurveClip(){stack=append(stack,ctm)}
            if op==displaylist.DlClipPop()||op==displaylist.DlUntransform(){if len(stack)==0{panic("transform scope underflow")};ctm=stack[len(stack)-1];stack=stack[:len(stack)-1]}
            if op==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==-65536{start:=displaylist.DlFillPathAt(t,at);x,y:=float64(port.CellsAt(t,start+2)),float64(port.CellsAt(t,start+3));out=append(out,fmt.Sprintf("%d:%.0f,%.0f",pg,ctm[0]*x+ctm[2]*y+ctm[4],ctm[1]*x+ctm[3]*y+ctm[5]))}
          };if len(stack)!=0{panic("unbalanced transform scopes")}
        };return fmt.Sprint(out)
      }
      red:=`<div style="width:20px;height:10px;background:red"></div>`
      check("HTML transforms: inline-block paints",painted("body{line-height:0}",`<span style="display:inline-block;vertical-align:top;transform:translate(12px,7px)">`+red+`</span>`,12800),"[0:768,448]")
      check("HTML transforms: ordinary inline is not transformable",painted("",`<span style="transform:translate(12px,7px);background:red;padding:2px">A</span>`,12800),"[0:0,-128]")
      check("HTML transforms: nested coordinate systems",painted("",`<div style="transform:translate(10px,20px)"><div style="transform:scale(2);transform-origin:0 0">`+red+`</div></div>`,12800),"[0:640,1280]")
      for _,pos:=range []string{"absolute","fixed"}{
        body:=`<div style="margin:20px 0 0 30px;width:100px;height:40px;padding:10px;border:2px solid;transform:translate(12px,7px)"><div style="position:`+pos+`;left:5px;top:7px;width:20px;height:10px;background:red"></div></div>`
        check("HTML transforms: transformed padding box contains "+pos,painted("",body,12800),"[0:3136,2304]")
      }
      check("HTML transforms: fixed skips intermediate relative box",painted("",`<div style="margin:20px 0 0 30px;width:100px;height:40px;transform:translate(12px,7px)"><div style="position:relative;left:50px;top:50px"><div style="position:fixed;left:5px;top:7px;width:20px;height:10px;background:red"></div></div></div>`,12800),"[0:3008,2176]")
      check("HTML transforms: unrelated fixed stays viewport based",painted("",`<div style="transform:translate(12px,7px);height:20px"></div><div style="position:fixed;left:5px;top:7px;width:20px;height:10px;background:red"></div>`,12800),"[0:320,448]")
      check("HTML transforms: monolithic box defers as a whole",painted("",`<div style="height:60px"></div><div style="transform:translate(0)"><div style="height:30px;background:red"></div><div style="height:30px;background:red"></div></div>`,6400),"[1:0,0 1:0,1920]")
      check("HTML transforms: overheight monolithic box overflows once",painted("",`<div style="transform:translate(0)"><div style="height:70px;background:red"></div><div style="height:70px;background:red"></div></div>`,6400),"[0:0,0 0:0,4480]")
      check("HTML transforms: table caption shares wrapper transform",painted("table{border-spacing:0}td{padding:0}",`<table style="transform:translate(12px,7px)"><caption style="background:red;height:10px">Caption</caption><tr><td style="width:100px;height:30px;background:red"></td></tr></table>`,12800),"[0:768,1088 0:768,448]")
      check("HTML transforms: table rows transform descendants",painted("table{border-spacing:0}td{padding:0}",`<table><tr style="transform:translate(12px,7px)"><td style="width:100px;height:30px;background:red"></td></tr></table>`,12800),"[0:768,448]")

      for _,row:=range []struct{css string;posed,zauto,z int32}{
        {"transform:none",0,1,0},{"transform:translate(0)",1,0,0},{"transform:translate(0);z-index:5",1,0,0},
        {"transform:translate(0);position:relative;z-index:5",1,0,5},{"transform:translate(0);opacity:.5;z-index:5",1,0,0},
      }{
        d:=eng.Expand(frame+`<div id=stack style="`+row.css+`"></div>`);pb:=port.NewCells();d.PaintBoxes(eng,pb);box:=int32(-1);for b:=int32(0);b<d.BoxCount(eng);b++{if d.BoxAt(eng,b,boxtree.BfEl())==byID(d,"stack"){box=b}}
        check("HTML transforms: stacking context "+row.css,fmt.Sprint(port.CellsAt(pb,box*6+2),port.CellsAt(pb,box*6+3),port.CellsAt(pb,box*6+4)),fmt.Sprint(row.posed,row.zauto,row.z))
      }
      check("HTML transforms: monolithic paragraph preserves line height",painted("body{line-height:20px}div{box-sizing:border-box}",`<div style="transform:translate(0);width:100px;padding:12px;background:red">A</div><div style="height:10px;background:red"></div>`,12800),"[0:0,2816 0:0,0]")
      check("HTML transforms: monolithic descendants preserve line height",painted("body{line-height:20px}div{box-sizing:border-box}",`<section style="transform:translate(0)"><div style="padding:12px;width:100px">A</div><div style="height:10px;background:red"></div></section>`,12800),"[0:0,2816]")
      check("HTML transforms: three dimensional origin",matrices("transform:rotateX(60deg);transform-origin:0 0 10px","div"),"[65536 0 0 32768 0 554]")
      check("HTML transforms: constant homogeneous divisor",matrices("transform:matrix3d(2,0,0,0,0,4,0,0,0,0,1,0,10,20,0,2);transform-origin:0 0","div"),"[65536 0 0 131072 320 640]")
      check("HTML transforms: singular matrices hide without singular PDF CTM",matrices("transform:scale(0)","div"),"")
      check("HTML transforms: monolithic ignores descendant forced breaks",painted("",`<div style="transform:translate(0)"><div style="height:30px;background:red"></div><div style="height:30px;background:red;break-before:page"></div></div>`,6400),"[0:0,0 0:0,1920]")
      pdf:=inflated(eng.Render(frame+`<p style="transform:rotate(5deg)">Text remains text</p>`,nomeapi.Medium{Inline:15360,FirstRoom:12800,NextRoom:12800}))
      check("HTML transforms: PDF retains text operators",fmt.Sprint(bytes.Contains(pdf,[]byte(" Tf"))&&bytes.Contains(pdf,[]byte(" cm"))&&len(imagesOf(pdf))==0),"true")

      typedScopes:=func(body string)string{
        d:=eng.Expand(frame+body);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:15360,FirstRoom:12800,NextRoom:12800});t:=port.NewCells();pr.DisplayList(eng,d,0,t)
        stack:=[]int32{};valid:=true
        for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a){op:=displaylist.DlOp(t,a)
          if op==displaylist.DlTransform()||op==displaylist.DlClipPush()||op==displaylist.DlCurveClip(){stack=append(stack,op)}
          if op==displaylist.DlUntransform()||op==displaylist.DlClipPop(){if len(stack)==0{valid=false;continue};head:=stack[len(stack)-1];stack=stack[:len(stack)-1];if (op==displaylist.DlUntransform())!=(head==displaylist.DlTransform()){valid=false}}
        };return fmt.Sprint(displaylist.DlClips(t),valid&&len(stack)==0)
      }
      check("HTML transforms: display-list transform scopes pair by type",typedScopes(`<div style="transform:translate(10px);width:100px;height:40px;background:red">A</div>`),"0 true")
      check("HTML transforms: mixed transform and clip scopes pair by type",typedScopes(`<div style="transform:translate(10px);overflow:hidden;border-radius:10px;width:100px;height:40px"><p style="transform:rotate(10deg)">A</p></div>`),"0 true")
      cfg.Setting("pdf-ua","yes");tagEng:=nomeapi.New(cfg)
      tagRender:=func(css string)[]byte{return tagEng.Render(frame+`<p style="`+css+`">AB</p>`,nomeapi.Medium{Inline:15360,FirstRoom:12800,NextRoom:12800})}
      tagControl:=tagRender("")
      for _,css:=range []string{"transform:none","transform-origin:0 0","transform-box:content-box"}{check("HTML transforms: inactive declaration preserves tagged bytes "+css,fmt.Sprint(bytes.Equal(tagControl,tagRender(css))),"true")}
      cfg.Setting("pdf-ua","no");nomeapi.New(cfg)


    }


    // D1174: Backgrounds3 6.1: border-box offsets/spread, padding-box inset,
    // first shadow on top. Lengths below are CSS pixels * 64 LayoutUnits.
    {
      cfg:=nomeapi.NewConfig();cfg.BaseURL="https://boxshadows.test/";cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(cfg)
      trace:=func(css string)string{
        d:=eng.Expand(`<style>body{margin:0}div{width:100px;height:40px;`+css+`}</style><div></div>`);d.Resolve(eng)
        pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t)
        parts:=[]string{}
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){
          if displaylist.DlOp(t,at)==37 { parts=append(parts,fmt.Sprintf("blur:%d:%d,%d,%d,%d",displaylist.DlArg(t,at,0),displaylist.DlArg(t,at,2),displaylist.DlArg(t,at,3),displaylist.DlArg(t,at,4),displaylist.DlArg(t,at,5)));continue }
          if displaylist.DlOp(t,at)!=displaylist.DlFill(){continue}
          c:=displaylist.DlFillColour(t,at);if c!=-65536&&c!=-16776961{continue}
          f:=displaylist.DlFillPathAt(t,at);n:=port.CellsAt(t,f+1);xmin,ymin,xmax,ymax:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30)
          for i:=int32(0);i<n;i++{x,y:=port.CellsAt(t,f+2+i*2),port.CellsAt(t,f+3+i*2);if x<xmin{xmin=x};if x>xmax{xmax=x};if y<ymin{ymin=y};if y>ymax{ymax=y}}
          part:=fmt.Sprintf("%d:%d,%d,%d,%d/r%d",c,xmin,ymin,xmax-xmin,ymax-ymin,port.CellsAt(t,f))
          if strings.Contains(css,"border-radius"){part+=fmt.Sprintf(":first=%d,%d",port.CellsAt(t,f+2),port.CellsAt(t,f+3))}
          if port.CellsAt(t,f)>1 {
            hf:=f+2+n*2;hn:=port.CellsAt(t,hf);hx,hy,hX,hY:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30)
            for j:=int32(0);j<hn;j++{x,y:=port.CellsAt(t,hf+1+j*2),port.CellsAt(t,hf+2+j*2);if x<hx{hx=x};if x>hX{hX=x};if y<hy{hy=y};if y>hY{hY=y}}
            part+=fmt.Sprintf(":hole=%d,%d,%d,%d",hx,hy,hX-hx,hY-hy)
            if strings.Contains(css,"border-radius"){part+=fmt.Sprintf(":hole-first=%d,%d",port.CellsAt(t,hf+1),port.CellsAt(t,hf+2))}
          }
          parts=append(parts,part)
        };return strings.Join(parts," | ")
      }
      for _,r:=range []struct{name,css,want string}{
        {"none control","box-shadow:none",""},
        {"zero height spread","height:0;box-shadow:10px 5px 0 3px red","-65536:448,128,6784,384/r1"},
        {"outer offsets","box-shadow:10px 5px red","-65536:640,320,6400,2560/r1"},
        {"negative offsets","box-shadow:-10px -5px red","-65536:-640,-320,6400,2560/r1"},
        {"positive spread","box-shadow:10px 5px 0 3px red","-65536:448,128,6784,2944/r1"},
        {"negative spread","box-shadow:10px 5px 0 -3px red","-65536:832,512,6016,2176/r1"},
        {"empty spread","box-shadow:0 0 0 -60px red",""},
        {"first shadow paints last","box-shadow:10px 5px red,-10px -5px blue","-16776961:-640,-320,6400,2560/r1 | -65536:640,320,6400,2560/r1"},
        {"color before lengths","box-shadow:red 10px 5px","-65536:640,320,6400,2560/r1"},
        {"default currentcolor","color:red;box-shadow:10px 5px","-65536:640,320,6400,2560/r1"},
        {"zero offsets clips own interior","box-shadow:0 0 red","-65536:0,0,6400,2560/r1"},
        {"inset complement","box-shadow:inset 10px 5px red","-65536:-64,-64,6528,2688/r2:hole=640,320,6400,2560"},
        {"inset with border","border:2px solid transparent;box-shadow:inset 10px 5px red","-65536:64,64,6528,2688/r2:hole=768,448,6400,2560"},
        {"inset positive spread","box-shadow:inset 10px 5px 0 4px red","-65536:-64,-64,6528,2688/r2:hole=896,576,5888,2048"},
        {"inset negative spread","box-shadow:inset 10px 5px 0 -4px red","-65536:-64,-64,6528,2688/r2:hole=384,64,6912,3072"},
        {"inset empty hole","box-shadow:inset 10px 5px 0 60px red","-65536:-64,-64,6528,2688/r2:hole=4480,4160,0,0"},
        {"inset padding radii","border:2px solid transparent;border-radius:16px;box-shadow:inset 10px 5px red","-65536:64,64,6528,2688/r2:first=64,64:hole=768,448,6400,2560:hole-first=768,1344"},
        {"rounded silhouette","border-radius:16px;box-shadow:10px 5px red","-65536:640,320,6400,2560/r1:first=640,1344"},
        {"percentage elliptical silhouette","border-radius:25% / 50%;box-shadow:10px 5px red","-65536:640,320,6400,2560/r1:first=640,1600"},
        {"spread corner cubic","border-radius:2px;box-shadow:10px 5px 0 8px red","-65536:128,-192,7424,3584/r1:first=128,232"},
        {"far positive blur retains its tail","box-shadow:60px 0 12px red","blur:768:2240,-1600,9600,5760"},
        {"far negative blur retains its tail","box-shadow:-60px 0 12px red","blur:768:-5440,-1600,9600,5760"},
        {"blur radius reaches painter","box-shadow:10px 5px 6px red","blur:384:-192,-512,8064,4224"},
        {"inset blur reaches painter","box-shadow:inset 10px 5px 6px red","blur:384:-832,-832,8064,4224"},
        {"relative calc","font-size:20px;box-shadow:calc((1em + 2px) * 2) -3px red","-65536:2816,-192,6400,2560/r1"},
        {"color first retains font context","font-size:20px;box-shadow:red 1em 0","-65536:1280,0,6400,2560/r1"},
        {"transparent control","box-shadow:10px 5px transparent",""},
        {"hidden control","visibility:hidden;box-shadow:10px 5px red",""},
        {"invalid negative blur control","box-shadow:10px 5px -2px red",""},
      }{check("CSS box shadows: "+r.name,trace(r.css),r.want)}

      // Break3 5.4: slice clips only at broken inline edges. Top/bottom
      // outer shadows remain visible on each visual fragment.
      visibleInlineShadow:=func(mode string)string{
        d:=eng.Expand(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:20px/24px A}p{width:50px;margin:0}span{box-shadow:0 4px red;box-decoration-break:`+mode+`}</style><p><span>AB AB AB</span></p>`);d.Resolve(eng)
        pr:=eng.Project(d,nomeapi.Medium{Inline:15360,FirstRoom:12800,NextRoom:12800});t:=port.NewCells();pr.DisplayList(eng,d,0,t)
        inPath:=func(first int32,x,y float64)bool{
          parity:=false;at:=first+1;rings:=port.CellsAt(t,first)
          for r:=int32(0);r<rings;r++{n:=port.CellsAt(t,at);at++;for j:=int32(0);j<n;j++{k:=(j+1)%n;ax,ay:=float64(port.CellsAt(t,at+2*j)),float64(port.CellsAt(t,at+2*j+1));bx,by:=float64(port.CellsAt(t,at+2*k)),float64(port.CellsAt(t,at+2*k+1));if (ay>y)!=(by>y)&&x<(bx-ax)*(y-ay)/(by-ay)+ax{parity=!parity}};at+=2*n};return parity
        }
        clips:=[]int32{};visible:=false;fills:=0
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){
          op:=displaylist.DlOp(t,at);if op==displaylist.DlClipPush(){clips=append(clips,displaylist.DlClipPathAt(t,at))};if op==displaylist.DlClipPop(){clips=clips[:len(clips)-1]}
          if op!=displaylist.DlFill()||displaylist.DlFillColour(t,at)!=-65536{continue};fills++;f:=displaylist.DlFillPathAt(t,at);n:=port.CellsAt(t,f+1);xmin,ymin,xmax,ymax:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30)
          for j:=int32(0);j<n;j++{x,y:=port.CellsAt(t,f+2+j*2),port.CellsAt(t,f+3+j*2);if x<xmin{xmin=x};if x>xmax{xmax=x};if y<ymin{ymin=y};if y>ymax{ymax=y}}
          for y:=ymin+32;y<ymax;y+=64{for x:=xmin+32;x<xmax;x+=64{painted:=inPath(f,float64(x),float64(y));for _,clip:=range clips{painted=painted&&inPath(clip,float64(x),float64(y))};visible=visible||painted}}
        };return fmt.Sprint(fills>1,visible)
      }
      check("CSS box shadows: sliced inline retains outer ink",visibleInlineShadow("slice"),"true true")
      check("CSS box shadows: cloned inline retains outer ink",visibleInlineShadow("clone"),"true true")
      for _,r:=range []struct{name,css string;images,masks int}{
        {"sharp remains vector","box-shadow:8px 6px red",0,0},
        {"blur creates only bounded mask","box-shadow:8px 6px 8px red",2,1},
        {"inset blur creates bounded mask","box-shadow:inset 8px 6px 8px red",2,1},
      }{
        pdf:=eng.Render(`<style>body{margin:0}div{width:100px;height:40px;`+r.css+`}</style><div></div>`,nomeapi.Medium{Inline:15360,FirstRoom:12800,NextRoom:12800})
        check("CSS box shadows: "+r.name,fmt.Sprint(len(imagesOf(pdf)),bytes.Count(pdf,[]byte("/SMask"))),fmt.Sprint(r.images,r.masks))
      }
    }

    // D1175: Text Decoration3 4/5.1. Shadow copies retain original glyph ids;
    // independent unshadowed origins let CSS px*64 predict their displacement.
    {
      cfg:=nomeapi.NewConfig();cfg.BaseURL="https://textshadows.test/";cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(cfg)
      tapeOf:=func(css,html,override string)*port.Cells{
        d:=eng.Expand(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0}p{margin:0;font:20px/24px A;`+css+`}`+override+`</style><p>`+html+`</p>`);d.Resolve(eng)
        pr:=eng.Project(d,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);return t
      }
      trace:=func(css,html string)string{
        base:=tapeOf(css,html,`*{text-shadow:none!important;color:black!important}`);orig:=map[int32][2]int32{}
        type key struct{font,size,gid,x,y,color int32};remaining:=map[key]int{}
        glyphKey:=func(t *port.Cells,at,g int32)key{return key{displaylist.DlGlyphFont(t,at),displaylist.DlGlyphSize(t,at),displaylist.DlGlyphId(t,at,g),displaylist.DlGlyphX(t,at,g),displaylist.DlGlyphY(t,at,g),displaylist.DlGlyphColour(t,at)}}
        for at:=int32(0);at<port.CellsLen(base);at=displaylist.DlNext(base,at){op:=displaylist.DlOp(base,at);if op!=displaylist.DlGlyphs()&&op!=29{continue};for i:=int32(0);i<displaylist.DlGlyphCount(base,at);i++{gid:=displaylist.DlGlyphId(base,at,i);orig[gid]=[2]int32{displaylist.DlGlyphX(base,at,i),displaylist.DlGlyphY(base,at,i)}}}
        main:=tapeOf(css,html,`*{text-shadow:none!important}`)
        for at:=int32(0);at<port.CellsLen(main);at=displaylist.DlNext(main,at){op:=displaylist.DlOp(main,at);if op!=displaylist.DlGlyphs()&&op!=29{continue};for g:=int32(0);g<displaylist.DlGlyphCount(main,at);g++{remaining[glyphKey(main,at,g)]++}}
        t:=tapeOf(css,html,"");type event struct{glyph bool;k key;token string};events:=[]event{};depth:=0;invisible:=false
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){op:=displaylist.DlOp(t,at)
          if op==25&&displaylist.DlArg(t,at,0)==3{invisible=true;continue};if op==26{invisible=false;continue}
          if op==37{events=append(events,event{token:fmt.Sprintf("blur:%d",displaylist.DlArg(t,at,0))});depth++;continue};if op==38{depth--;continue};if depth>0||invisible||(op!=displaylist.DlGlyphs()&&op!=29){continue}
          for g:=int32(0);g<displaylist.DlGlyphCount(t,at);g++{events=append(events,event{glyph:true,k:glyphKey(t,at,g)})}
        }
        keep:=make([]bool,len(events));for i:=len(events)-1;i>=0;i--{e:=events[i];if e.glyph&&remaining[e.k]>0{remaining[e.k]--;continue};keep[i]=true}
        parts:=[]string{};for i,e:=range events{if !keep[i]{continue};if !e.glyph{parts=append(parts,e.token);continue};o,ok:=orig[e.k.gid];if !ok{parts=append(parts,"unknown glyph");continue};parts=append(parts,fmt.Sprintf("%d:%d,%d",e.k.color,e.k.x-o[0],e.k.y-o[1]))};return strings.Join(parts," | ")
      }
      for _,r:=range []struct{name,css,html,want string}{
        {"none control","text-shadow:none","AB",""},
        {"positive offsets","text-shadow:10px 5px red","AB","-65536:640,320 | -65536:640,320"},
        {"negative offsets","text-shadow:-10px -5px red","AB","-65536:-640,-320 | -65536:-640,-320"},
        {"zero still copies glyphs","text-shadow:0 0 red","AB","-65536:0,0 | -65536:0,0"},
        {"color first","text-shadow:red 10px 5px","AB","-65536:640,320 | -65536:640,320"},
        {"current color","color:red;text-shadow:10px 5px","AB","-65536:640,320 | -65536:640,320"},
        {"explicit current color","color:blue;text-shadow:currentColor 10px 5px","AB","-16776961:640,320 | -16776961:640,320"},
        {"first shadow paints last","text-shadow:10px 5px red,-10px -5px blue","AB","-16776961:-640,-320 | -16776961:-640,-320 | -65536:640,320 | -65536:640,320"},
        {"relative math","text-shadow:calc((1em + 2px) * 2) -3px red","AB","-65536:2816,-192 | -65536:2816,-192"},
        {"color preserves em context","text-shadow:red 1em 0","AB","-65536:1280,0 | -65536:1280,0"},
        {"inherited offsets","text-shadow:10px 5px red","<span>AB</span>","-65536:640,320 | -65536:640,320"},
        {"inherited lengths use declaring font","text-shadow:1em 0 red","<span style='font-size:10px'>AB</span>","-65536:1280,0 | -65536:1280,0"},
        {"child can reset inherited list","text-shadow:10px 5px red","<span style='text-shadow:none'>AB</span>",""},
        {"explicit shadow survives transparent text","color:transparent;text-shadow:10px 5px red","AB","-65536:640,320 | -65536:640,320"},
        {"transparent shadow control","text-shadow:10px 5px transparent","AB",""},
        {"hidden control","visibility:hidden;text-shadow:10px 5px red","AB",""},
        {"negative blur invalid","text-shadow:10px 5px -2px red","AB",""},
        {"spread not in grammar","text-shadow:10px 5px 0 3px red","AB",""},
        {"inset not in grammar","text-shadow:inset 10px 5px red","AB",""},
        {"blur uses shared scope","text-shadow:10px 5px 6px red","AB","blur:384"},
        {"multiple blurred shadows","text-shadow:10px 5px 6px red,-10px -5px 4px blue","AB","blur:256 | blur:384"},
      }{check("CSS text shadows: "+r.name,trace(r.css,r.html),r.want)}
      for _,r:=range []struct{name,css string;images,masks int}{
        {"sharp shadows remain native text","text-shadow:8px 6px red",0,0},
        {"blur leaves main text native","text-shadow:8px 6px 8px red",2,1},
      }{
        pdf:=eng.Render(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:20px A;`+r.css+`}</style>AB`,nomeapi.Medium{Inline:15360,FirstRoom:12800,NextRoom:12800})
        check("CSS text shadows: "+r.name,fmt.Sprint(len(imagesOf(pdf)),bytes.Count(pdf,[]byte("/SMask"))),fmt.Sprint(r.images,r.masks))
      }
      // A nonempty finite glyph blurred by a positive Gaussian has positive,
      // partial coverage. The actual encoded planes are inflated independently.
      for _,f:=range []struct{name string;data []byte}{{"TrueType",realFont},{"CFF",cffFace}}{
        fc:=nomeapi.NewConfig();fc.BaseURL="https://textshadows-font.test/";fontBytes:=f.data;fc.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:fontBytes}});fe:=nomeapi.New(fc)
        pdf:=fe.Render(`<style>@font-face{font-family:A;src:url(a.font)}body{margin:0;font:20px A;text-shadow:8px 6px 8px red}</style>AB`,nomeapi.Medium{Inline:15360,FirstRoom:12800,NextRoom:12800});maxAlpha:=byte(0)
        for _,im:=range imagesOf(pdf){if strings.Contains(im.dict,"/DeviceGray"){for _,v:=range im.plain{if v>maxAlpha{maxAlpha=v}}}}
        check("CSS text shadows: "+f.name+" encoded blur retains glyph ink",fmt.Sprint(maxAlpha>0,maxAlpha<255,bytes.Contains(pdf,[]byte("/ToUnicode"))),"true true true")
      }
      for _,margin:=range []int{0,100}{
        pdf:=eng.Render(fmt.Sprintf(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0}p{margin:%dpx 0 0;width:48px;height:24px;font:20px/24px A;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;text-shadow:0 0 4px red}</style><p>ABABAB</p>`,margin),nomeapi.Medium{Inline:300*64,FirstRoom:240*64,NextRoom:240*64});maxAlpha:=byte(0)
        for _,im:=range imagesOf(pdf){if strings.Contains(im.dict,"/DeviceGray"){for _,v:=range im.plain{if v>maxAlpha{maxAlpha=v}}}}
        check(fmt.Sprintf("CSS text shadows: ellipsis mask retains ink at margin %d",margin),fmt.Sprint(maxAlpha>0),"true")
      }
      {
        t:=tapeOf("color:transparent;text-shadow:8px 6px 8px red","AB","");native:=int32(0);depth:=0
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){op:=displaylist.DlOp(t,at);if op==37{depth++};if op==38{depth--};if depth==0&&(op==displaylist.DlGlyphs()||op==29){native+=displaylist.DlGlyphCount(t,at)}}
        check("CSS text shadows: transparent foreground retains native logical glyphs",fmt.Sprint(native),"2")
      }
      for _,color:=range []string{"black","transparent"}{
        pdf:=eng.Render(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:20px A;color:`+color+`;text-shadow:60px 6px 8px red}</style>AB`,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64})
        packets:=regexp.MustCompile(`(?m)^BT\n/F[0-9]+ `).FindAll(inflated(pdf),-1)
        check("CSS text shadows: blurred copies retain native text packets "+color,fmt.Sprint(len(packets)),"2")
      }
    }



    // D1177: Sizing4 4.1-4.4: spec sizes in CSS pixels, observed by
    // aspectratio-chrome through the acceptance CDP harness before fixing.
    {
      ratioConfig:=nomeapi.NewConfig();ratioConfig.BaseURL="https://ratio.test/";ratioConfig.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(ratioConfig)
      var ratioCases []struct{Name,CSS,Markup string; Width,Height,Child int32; ParentCSS string `json:"parent_css"`}
      ratioBytes,ratioError:=os.ReadFile(filepath.Join(filepath.Dir(os.Args[1]),"acceptance/aspectinput/cases.json"));if ratioError!=nil{panic(ratioError)};if err:=json.Unmarshal(ratioBytes,&ratioCases);err!=nil{panic(err)}
      for _,r:=range ratioCases {
        child:="";if r.Child>0{child=`<div style="height:100px"></div>`};markup:=`<div id=probe>`+child+`</div>`;if r.Markup!=""{markup=strings.ReplaceAll(r.Markup,"{id}","probe")};if r.ParentCSS!=""{markup=`<section style="`+r.ParentCSS+`">`+markup+`</section>`}
        d:=eng.Expand(`<!doctype html><style>@font-face{font-family:Ratio;src:url(a.ttf)}body{margin:0;width:200px;font-family:Ratio}#probe{background:red;`+r.CSS+`}</style>`+markup);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:200*64,FirstRoom:400*64,NextRoom:400*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);got:="0,0"
        for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a){if displaylist.DlOp(t,a)==displaylist.DlFill()&&displaylist.DlFillColour(t,a)==-65536 {f:=displaylist.DlFillPathAt(t,a);n:=port.CellsAt(t,f+1);var x,y int32;for i:=int32(0);i<n;i++{xx,yy:=port.CellsAt(t,f+2+i*2),port.CellsAt(t,f+3+i*2);if xx>x{x=xx};if yy>y{y=yy}};got=fmt.Sprintf("%d,%d",x,y)}}
        check("aspect ratio: "+r.Name,got,fmt.Sprintf("%d,%d",r.Width*64,r.Height*64))
      }
    }

    // D1187: HTML 4.10 initial value/selectedness and rendering 15.5.
    // Cases are authored independently and printed by formprint-chrome.
    {
      var cases []struct{Name,HTML,Text string};raw,err:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/forminput/cases.json"));if err!=nil{panic(err)};if err=json.Unmarshal(raw,&cases);err!=nil{panic(err)}
      c:=nomeapi.NewConfig();c.BaseURL="https://forms.test/";c.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(c)
      frame:=`<!doctype html><style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:16px A}input,select,textarea,button,label{font:16px A}#probe{display:block;width:240px}textarea{height:64px}</style>`
      glyphs:=func(markup string)string{d:=eng.Expand(frame+markup);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64});var ids []int32;for page:=int32(0);page<pr.Pages();page++{t:=port.NewCells();pr.DisplayList(eng,d,page,t);for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlGlyphs()||displaylist.DlOp(t,at)==29{for j:=int32(0);j<displaylist.DlGlyphCount(t,at);j++{id:=displaylist.DlGlyphId(t,at,j);if id!=3{ids=append(ids,id)}}}}};return fmt.Sprint(ids)}
      for _,r:=range cases {check("static forms: "+r.Name,glyphs(r.HTML),glyphs(`<span id=probe>`+html.EscapeString(r.Text)+`</span>`))}
      // Chrome native date segments have one CSS px on each side of
      // each slash; compare relative pens to independently shaped text.
      {
        pens:=func(markup string)[]int32{d:=eng.Expand(frame+markup);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);var xs []int32;for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlGlyphs(){for j:=int32(0);j<displaylist.DlGlyphCount(t,at);j++{xs=append(xs,displaylist.DlGlyphX(t,at,j))}}};return xs}
        native,plain:=pens(`<input id=probe type=date value=2026-10-27>`),pens(`<span id=probe>10/27/2026</span>`);var delta []int32;if len(native)==10&&len(plain)==10{for j:=range native{delta=append(delta,native[j]-native[0]-plain[j]+plain[0])}};check("static forms: date segment spacing",fmt.Sprint(delta),"[0 0 64 128 128 192 256 256 256 256]")
      }
      // HTML 15.3.12: 200 content + 16 padding + 4 border = 220;
      // 20 legend + 8 top padding + 20 body + 10 bottom edge = 58.
      for _,r:=range cases {if r.Name!="fieldset caption"&&r.Name!="fieldset automatic caption"{continue};captionWidth:="4096";if r.Name=="fieldset automatic caption"{captionWidth="1622"};d:=eng.Expand(frame+r.HTML);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t)
        for _,row:=range []struct{name,want string;color int32}{{"fieldset","0,576,14080,3136",-986896},{"legend","640,0,"+captionWidth+",1280",-65536},{"body","640,1792,12800,1280",-16776961}}{got:="missing";for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==row.color{p:=displaylist.DlFillPathAt(t,at);n:=port.CellsAt(t,p+1);x0,y0,x1,y1:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30);for j:=int32(0);j<n;j++{x,y:=port.CellsAt(t,p+2+j*2),port.CellsAt(t,p+3+j*2);if x<x0{x0=x};if x>x1{x1=x};if y<y0{y0=y};if y>y1{y1=y}};got=fmt.Sprintf("%d,%d,%d,%d",x0,y0,x1-x0,y1-y0)}};check("static forms: geometry "+row.name,got,row.want)}
      }
      for _,r:=range []struct{markup string;width int32}{{`<progress id=probe max=10 value=4></progress>`,96*64},{`<meter id=probe max=10 value=6></meter>`,144*64}}{d:=eng.Expand(frame+r.markup);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);got:=int32(-1);for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill(){color:=displaylist.DlFillColour(t,at);if color==-16747009||color==-15696880{p:=displaylist.DlFillPathAt(t,at);got=port.CellsAt(t,p+4)-port.CellsAt(t,p+2)}}};check("static forms: native fractional bar "+r.markup,fmt.Sprint(got),fmt.Sprint(r.width))}
      for _,typ:=range []string{"checkbox","radio"}{for _,state:=range []string{""," checked"}{d:=eng.Expand(frame+`<input id=probe type=`+typ+state+`>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);blue:=false;for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==-16747009{blue=true}};check("static forms: native checked mark "+typ+state,fmt.Sprint(blue),fmt.Sprint(state!=""))}}
      {
        d:=eng.Expand(frame+`<form><input id=probe type=radio name=pay checked><input type=radio name=pay checked></form>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);blue:=0;for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==-16747009{blue++}};check("static forms: radio group last checked wins",fmt.Sprint(blue),"2")
      }
      // SPEC 2.3: the returned display-list command count agrees with
      // the actual tape. Native paths and caption clips count as commands.
      for _,markup:=range []string{`<input type=checkbox>`,`<input type=checkbox checked>`,`<input type=radio>`,`<input type=radio checked>`,`<select><option>Paid</option></select>`,`<progress value=.4></progress>`,`<meter value=.6></meter>`,`<input type=date value=2026-10-27>`,`<fieldset><legend>Billing</legend>Body</fieldset>`}{
        d:=eng.Expand(frame+markup);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();reported:=pr.DisplayList(eng,d,0,t);actual:=int32(0);for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){actual++};check("static forms: command count "+markup,fmt.Sprint(reported),fmt.Sprint(actual))
      }
      c.Setting("pdf-ua","yes");tageng:=nomeapi.New(c);tagged:=string(inflated(tageng.Render(`<html lang=en><title>Static forms</title>`+frame+`<label for=x>Customer</label><input id=x value=ABC><input type=checkbox checked aria-label=Paid><input type=radio aria-label=Transfer><button>Approve</button><progress aria-hidden=true value=.4></progress><meter aria-hidden=true value=.6></meter></html>`,nomeapi.Medium{Inline:320*64,FirstRoom:200*64,NextRoom:200*64})))
      for _,token:=range []string{"/Role /tv /checked /off","/Role /cb /checked /on","/Role /rb /checked /off","/Role /pb /checked /off","/Desc "+pdfWideText("Customer")} {check("static forms: tagged "+token,fmt.Sprint(strings.Contains(tagged,token)),"true")}
      check("static forms: four semantic controls",fmt.Sprint(strings.Count(tagged,"/S /Form ")),"4")
      check("static forms: no interactive fields",fmt.Sprint(strings.Contains(tagged,"/AcroForm")||strings.Contains(tagged,"/Subtype /Widget")),"false")
      c.Setting("pdf-ua","no");nomeapi.New(c)

    }

    // D1186: Filter Effects1 6.1/13.1. Expectations are independent
    // sRGB formulae in filterinput/cases.json, cross-checked in Chrome print.
    {
      var cases []struct{Name,CSS,HTML string;RGB []int32}
      raw,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/filterinput/cases.json"));if e!=nil{panic(e)};if e=json.Unmarshal(raw,&cases);e!=nil{panic(e)}
      c:=nomeapi.NewConfig();c.BaseURL="https://filter.test/";c.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(c)
      nativeColors:=func(pdf []byte)[][]int32 {
        var colors [][]int32;var current []int32
        for _,line:=range strings.Split(string(inflated(pdf)),"\n"){
          fields:=strings.Fields(line);if len(fields)==4&&fields[3]=="rg"{current=nil;for j:=0;j<3;j++{v,err:=strconv.ParseFloat(fields[j],64);if err!=nil{current=nil;break};current=append(current,int32(v*256+0.5))};if len(current)==3{colors=append(colors,append([]int32{},current...))}}
          if len(fields)>0&&(fields[len(fields)-1]=="f"||fields[len(fields)-1]=="f*"||fields[len(fields)-1]=="B"||fields[len(fields)-1]=="B*"){if len(current)==3{colors=append(colors,append([]int32{},current...))}}
        };return colors
      }
      frame:=`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:12px A}</style>`
      for index,r:=range cases{
        if index>=53&&r.Name!="per-function clamping"&&r.Name!="native inline glyph"&&r.Name!="native SVG glyph"&&r.Name!="long matrix chain"{continue}
        pdf:=eng.Render(frame+r.HTML,nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64});colors:=nativeColors(pdf);found:=false
        for _,color:=range colors{good:=true;for j,v:=range r.RGB{d:=color[j]-v;if d<0{d=-d};if d>2{good=false}};if good{found=true}}
        check("CSS filters: native color "+r.Name,fmt.Sprint(found),"true")
      }
      for _,r:=range []struct{css,token string}{{"opacity(.5)","/ca 0.5"},{"drop-shadow(20px 20px black)","/SMask"}}{
        pdf:=inflated(eng.Render(frame+`<div style="width:80px;height:40px;background:rgb(200,80,40);filter:`+r.css+`">Native foreground</div>`,nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64}));check("CSS filters: effect reaches PDF "+r.css,fmt.Sprint(bytes.Contains(pdf,[]byte(r.token))),"true")
      }
    }

    // D1186 native resource admission uses the same independently authored
    // and Chrome-printed cases; raster pixels are checked by filterprint-proof.
    {
      var cases []struct{Name string; Raster bool; AuthoredBitmap bool `json:"authored_bitmap"`}
      raw,err:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/filterinput/cases.json"));if err!=nil{panic(err)};if err=json.Unmarshal(raw,&cases);err!=nil{panic(err)}
      c:=nomeapi.NewConfig();c.BaseURL="https://filter.test/";c.Resolver("https",func(u string)resources.Outcome{
        path:=strings.TrimPrefix(u,"https://filter.test/");if strings.HasSuffix(path,".ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}}
        b,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance",path));if e!=nil{return resources.Outcome{Kind:resources.Absent}};return resources.Outcome{Kind:resources.Found,Bytes:b}
      });eng:=nomeapi.New(c)
      for i,r:=range cases {
        input,e:=os.ReadFile(filepath.Join(os.Args[1],fmt.Sprintf("../acceptance/filterinput/case-%02d.html",i)));if e!=nil{panic(e)}
        pdf:=eng.Render(string(input),nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64})
        check("CSS filters: source admission "+r.Name,fmt.Sprint(bytes.Contains(pdf,[]byte("/Subtype /Image"))),fmt.Sprint(r.Raster||r.AuthoredBitmap))
        if r.AuthoredBitmap && strings.Contains(r.Name,"native PNG") {check("CSS filters: source compression retained "+r.Name,fmt.Sprint(bytes.Contains(pdf,[]byte("/DeviceN"))),"true")}

        if i>=80&&i<=84 {
          d:=eng.Expand(string(input));d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);got:="missing"
          for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==-65536{q:=displaylist.DlFillPathAt(t,at);got=fmt.Sprintf("%d,%d",port.CellsAt(t,q+2),port.CellsAt(t,q+3))}}
          want:="640,640";if i==80||i==82{want="2560,1920"};check("CSS filters: containing block "+r.Name,got,want)
        }
      }
    }

    // D1185: Position3 3.4, unscrolled sticky constraints retain normal flow.
    {
      for _,r:=range []struct{name,position string;spacer,want int32}{{"first sticky","sticky",0,20},{"later sticky","sticky",60,60},{"first relative control","relative",0,20},{"later relative control","relative",60,80}}{
        c:=nomeapi.NewConfig();c.BaseURL="https://sticky.test/";c.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(c);d:=eng.Expand(fmt.Sprintf(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:12px A}section{height:180px}#probe{position:%s;top:20px;height:20px;width:80px;background:red}</style><section><div style="height:%dpx"></div><div id=probe></div></section>`,r.position,r.spacer));d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);got:=int32(-1)
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==-65536{q:=displaylist.DlFillPathAt(t,at);got=port.CellsAt(t,q+3)}}
        check("sticky print: "+r.name,fmt.Sprint(got),fmt.Sprint(r.want*64))
      }
    }

    {
      var cases []struct{Name,HTML string;Rect []int32};raw,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/stickyinput/cases.json"));if e!=nil{panic(e)};if e=json.Unmarshal(raw,&cases);e!=nil{panic(e)}
      c:=nomeapi.NewConfig();c.BaseURL="https://sticky-cases.test/";c.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(c)
      for _,r:=range []struct{css string;want string}{{"position:sticky","1 0 0"},{"position:sticky;z-index:5","1 0 5"},{"position:relative","1 1 0"},{"position:static","0 1 0"}}{d:=eng.Expand(`<div id=stack style="`+r.css+`"></div>`);pb:=port.NewCells();d.PaintBoxes(eng,pb);box:=int32(-1);for b:=int32(0);b<d.BoxCount(eng);b++{if d.BoxAt(eng,b,boxtree.BfEl())==byID(d,"stack"){box=b}};check("sticky print: stacking "+r.css,fmt.Sprint(port.CellsAt(pb,box*6+2),port.CellsAt(pb,box*6+3),port.CellsAt(pb,box*6+4)),r.want)}
      for _,r:=range cases{
        d:=eng.Expand(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:12px A}.case{height:180px}</style><section class=case>`+r.HTML+`</section>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);var got []int32
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==int32(-1043416){f:=displaylist.DlFillPathAt(t,at);n:=port.CellsAt(t,f+1);x0,y0,x1,y1:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30);for j:=int32(0);j<n;j++{x,y:=port.CellsAt(t,f+2+j*2),port.CellsAt(t,f+3+j*2);if x<x0{x0=x};if x>x1{x1=x};if y<y0{y0=y};if y>y1{y1=y}};got=[]int32{x0,y0,x1-x0,y1-y0}}}
        want:=make([]int32,4);for i,v:=range r.Rect{want[i]=v*64};check("sticky print: geometry "+r.Name,fmt.Sprint(got),fmt.Sprint(want))
      }
    }

    {
      c:=nomeapi.NewConfig();c.BaseURL="https://sticky-pages.test/";c.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(c)
      for _,r:=range []struct{name string;rects [][]int32}{{"two-top",[][]int32{{0,20,80,20},{0,0,80,20}}},{"bottom-before-next",[][]int32{{0,140,80,20},{}}},{"bottom-after-first",[][]int32{{},{0,0,80,20}}}}{
        raw,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/stickyinput/"+r.name+".html"));if e!=nil{panic(e)};d:=eng.Expand(string(raw));d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:240*64,FirstRoom:180*64,NextRoom:180*64});check("sticky print: pages "+r.name,fmt.Sprint(pr.Pages()),"2")
        for page,want:=range r.rects{t:=port.NewCells();pr.DisplayList(eng,d,int32(page),t);var got []int32;x0,y0,x1,y1:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30)
         for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==int32(-1043416){f:=displaylist.DlFillPathAt(t,at);n:=port.CellsAt(t,f+1);for j:=int32(0);j<n;j++{x,y:=port.CellsAt(t,f+2+j*2),port.CellsAt(t,f+3+j*2);if x<x0{x0=x};if x>x1{x1=x};if y<y0{y0=y};if y>y1{y1=y}}}}
         if y0<0{y0=0};if y1>180*64{y1=180*64};if y1>y0&&x1>x0{got=[]int32{x0,y0,x1-x0,y1-y0}};expected:=make([]int32,len(want));for i,v:=range want{expected[i]=v*64};check(fmt.Sprintf("sticky print: pagination %s page%d",r.name,page),fmt.Sprint(got),fmt.Sprint(expected))
        }
      }
    }

    // D1184: Images3 5.2 and SVG1.1 11.7.5, image dictionaries are per use.
    {
      pngBytes:=buildPNG(2,1,2,false,nil,nil,func(x,y,c int)byte {if c==x {return 255};return 0});c:=nomeapi.NewConfig();c.BaseURL="https://interpolate.test/";c.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Found,Bytes:pngBytes}});eng:=nomeapi.New(c)
      for _,r:=range []struct{css,want string}{{"auto",""},{"pixelated","false"},{"crisp-edges","false"},{"smooth","true"}}{
        pdf:=readable(eng.Render(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:12px A;image-rendering:`+r.css+`}</style><img src="x.png" width=80 height=40>`,nomeapi.Medium{Inline:200*64,FirstRoom:120*64,NextRoom:120*64}))
        value:="";if bytes.Contains(pdf,[]byte("/Interpolate false")){value="false"};if bytes.Contains(pdf,[]byte("/Interpolate true")){value="true"};check("image rendering: inherited "+r.css,value,r.want)
      }
    }

    {
      var cases []struct{Name,HTML string;Mode int32};raw,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/renderinput/cases.json"));if e!=nil{panic(e)};if e=json.Unmarshal(raw,&cases);e!=nil{panic(e)}
      pngBytes:=buildPNG(2,1,2,false,nil,nil,func(x,y,c int)byte {if c==x{return 255};return 0});c:=nomeapi.NewConfig();c.BaseURL="https://sampling.test/";c.Resolver("https",func(u string)resources.Outcome{if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Found,Bytes:pngBytes}});eng:=nomeapi.New(c)
      for _,r:=range cases{
        pdf:=readable(eng.Render(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:12px A}</style>`+r.HTML,nomeapi.Medium{Inline:200*64,FirstRoom:120*64,NextRoom:120*64}));value:="auto";if bytes.Contains(pdf,[]byte("/Interpolate false")){value="nearest"};if bytes.Contains(pdf,[]byte("/Interpolate true")){value="smooth"};check("image rendering: "+r.Name,value,[]string{"auto","nearest","smooth"}[r.Mode])
      }
      pdf:=readable(eng.Render(`<style>@font-face{font-family:A;src:url(a.ttf)}body{font:12px A}</style><img src=x.png style="image-rendering:pixelated" width=40 height=20><img src=x.png style="image-rendering:smooth" width=40 height=20>`,nomeapi.Medium{Inline:200*64,FirstRoom:120*64,NextRoom:120*64}));check("image rendering: same asset independent uses",fmt.Sprint(bytes.Contains(pdf,[]byte("/Interpolate true"))&&bytes.Contains(pdf,[]byte("/Interpolate false"))),"true")
    }

    // D1183: Compositing1 3.2-3.4 and 10; independent float arithmetic
    // and screen/print witnesses are recorded by htmlblends-chrome.
    {
      var cases []struct{Name,HTML string;Mode int32;SVG bool}
      b,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/blendinput/cases.json"));if e!=nil{panic(e)};if e=json.Unmarshal(b,&cases);e!=nil{panic(e)}
      names:=[]string{"Normal","Multiply","Screen","Overlay","Darken","Lighten","ColorDodge","ColorBurn","HardLight","SoftLight","Difference","Exclusion","Hue","Saturation","Color","Luminosity"}
      blendConfig:=nomeapi.NewConfig();blendConfig.BaseURL="https://blend.test/";blendConfig.Resolver("https",func(u string) resources.Outcome{if strings.HasSuffix(u,"a.ttf"){return resources.Outcome{Kind:resources.Found,Bytes:realFont}};return resources.Outcome{Kind:resources.Absent}});eng:=nomeapi.New(blendConfig)
      for _,r:=range cases{
        d:=eng.Expand(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font:12px A}.sheet{position:relative;width:200px;height:120px;overflow:hidden}.backdrop,.wrap{position:absolute;left:20px;top:20px;width:80px;height:40px}.backdrop{background:rgb(64,128,192)}.source{width:80px;height:40px;background:rgb(192,96,32)}</style><section class=sheet>`+r.HTML+`</section>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:200*64,FirstRoom:120*64,NextRoom:120*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t)
        if !r.SVG {
          var groups []int32;var walk func(int32,int32);walk=func(from,end int32){for a:=from;a<end;a=displaylist.DlNext(t,a){op:=displaylist.DlOp(t,a);if op==33||op==20{header:=int32(3);count:=displaylist.DlArg(t,a,2);if op==33{header=4;count=displaylist.DlArg(t,a,3)};walk(a+2+header+count,displaylist.DlNext(t,a))}else if op==displaylist.DlGroup(){groups=append(groups,displaylist.DlArg(t,a,0))}}};walk(0,port.CellsLen(t))
          var want []int32;if r.Mode>0{want=[]int32{255+256*r.Mode+4096}}
          switch r.Name{case "backdrop explicit isolate","backdrop z-index zero","backdrop transform context","backdrop clip context","backdrop mask context":want=[]int32{4351,4607};case "opacity isolates child blend":want=[]int32{4224,4607};case "group blend and opacity applied once":want=[]int32{4480}}
          check("CSS blend: native context "+r.Name,fmt.Sprint(groups),fmt.Sprint(want))
        }
        pdf:=readable(eng.Emit(pr,d));found:=bytes.Contains(pdf,[]byte("/BM /"+names[r.Mode]));check("CSS blend: PDF mode "+r.Name,fmt.Sprint(found),fmt.Sprint(r.Mode>0))
      }
    }

    // D1182: Masking1 7.1-7.10. Chrome pixels independently cover source,
    // interpretation, placement/repetition, box mappings and Porter-Duff layers.
    {
      var cases []struct{Name,CSS string;ExpectedMask bool `json:"expected_mask"`;ExpectedTile []int32 `json:"expected_tile"`;ExpectedBlends []int32 `json:"expected_blends"`;ExpectedModes []int32 `json:"expected_modes"`}
      b,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/maskinput/cases.json"));if e!=nil{panic(e)};if e=json.Unmarshal(b,&cases);e!=nil{panic(e)}
      eng:=nomeapi.New(nomeapi.NewConfig())
      for _,r:=range cases{
        d:=eng.Expand(`<style>body{margin:0}#probe{position:absolute;left:20px;top:20px;width:80px;height:40px;box-sizing:border-box;background:red;`+r.CSS+`}</style><svg width="0" height="0" style="position:absolute"><defs><mask id="m" maskUnits="objectBoundingBox" maskContentUnits="objectBoundingBox"><rect width=".5" height="1" fill="red"/></mask></defs></svg><div id=probe></div>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:200*64,FirstRoom:120*64,NextRoom:120*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);found:=false
        for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a){if displaylist.DlOp(t,a)==33{found=true}};check("HTML mask: context "+r.Name,fmt.Sprint(found),fmt.Sprint(r.ExpectedMask))
        if len(r.ExpectedTile)>0{
          var first []int32;var find func(int32,int32);find=func(from,end int32){for a:=from;a<end&&first==nil;a=displaylist.DlNext(t,a){op:=displaylist.DlOp(t,a);if op==33||op==20{header:=int32(3);count:=displaylist.DlArg(t,a,2);if op==33{header=4;count=displaylist.DlArg(t,a,3)};find(a+2+header,a+2+header+count);find(a+2+header+count,displaylist.DlNext(t,a))}else if op==displaylist.DlTile(){for j:=int32(5);j<11;j++{first=append(first,displaylist.DlArg(t,a,j))}}}};find(0,port.CellsLen(t));check("HTML mask: tile "+r.Name,fmt.Sprint(first),fmt.Sprint(r.ExpectedTile))
        }
        if len(r.ExpectedBlends)>0||len(r.ExpectedModes)>0{
          var blends,modes []int32;var walk func(int32,int32);walk=func(from,end int32){for a:=from;a<end;a=displaylist.DlNext(t,a){op:=displaylist.DlOp(t,a);if op==33||op==20{header:=int32(3);count:=displaylist.DlArg(t,a,2);if op==33{header=4;count=displaylist.DlArg(t,a,3);modes=append(modes,displaylist.DlArg(t,a,2))};walk(a+2+header,a+2+header+count);walk(a+2+header+count,displaylist.DlNext(t,a))}else if op==displaylist.DlGroup(){if b:=displaylist.DlArg(t,a,0)/256;b>0{blends=append(blends,b)}}}};walk(0,port.CellsLen(t));if len(r.ExpectedBlends)>0{check("HTML mask: composite "+r.Name,fmt.Sprint(blends),fmt.Sprint(r.ExpectedBlends))};if len(r.ExpectedModes)>0{check("HTML mask: interpretation "+r.Name,fmt.Sprint(modes),fmt.Sprint(r.ExpectedModes))}
        }
        pdf:=eng.Emit(pr,d);check("HTML mask: PDF "+r.Name,fmt.Sprint(bytes.Contains(readable(pdf),[]byte("/SMask"))),fmt.Sprint(r.ExpectedMask))
      }
    }

    // D1182: a PDF page can exceed the configured CSS viewport. Opaque
    // mask coverage belongs to page paint space, including transformed no-clip.
    {
      b,e:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/maskinput/page-geometry.html"));if e!=nil{panic(e)};eng:=nomeapi.New(nomeapi.NewConfig());d:=eng.Expand(string(b));d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:1200*64,FirstRoom:1000*64,NextRoom:1000*64});pdf:=readable(eng.Emit(pr,d));check("HTML mask: actual page media",fmt.Sprint(bytes.Contains(pdf,[]byte("/MediaBox [0 0 900 750]"))),"true");check("HTML mask: page coverage is not the configured viewport",fmt.Sprint(bytes.Contains(pdf,[]byte("/BBox [0 0 600 450]"))),"false")
    }

    // D1181: Masking1 5.1 and Shapes1 3.1, independently derived in
    // htmlclipinput/cases.json; all coordinates are page-space LayoutUnits.
    {
      var clipCases []struct{Name,CSS,Expected string}
      data,err:=os.ReadFile(filepath.Join(os.Args[1],"../acceptance/htmlclipinput/cases.json"));if err!=nil{panic(err)};if err=json.Unmarshal(data,&clipCases);err!=nil{panic(err)}
      eng:=nomeapi.New(nomeapi.NewConfig())
      for _,r:=range clipCases{
        d:=eng.Expand(`<style>body{margin:0}#probe{position:absolute;left:20px;top:20px;width:80px;height:40px;box-sizing:border-box;background:red;`+r.CSS+`}</style><div id=probe></div>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);got:=""
        for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a){if displaylist.DlOp(t,a)!=12{continue};first:=a+3;end:=a+2+displaylist.DlLen(t,a);lx,ly,hx,hy:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30);found:=false
          for first<end{n:=port.CellsAt(t,first+1);for j:=int32(0);j<n;j+=2{x,y:=port.CellsAt(t,first+2+j)/16,port.CellsAt(t,first+3+j)/16;found=true;if x<lx{lx=x};if y<ly{ly=y};if x>hx{hx=x};if y>hy{hy=y}};first+=2+n};if !found{got=fmt.Sprintf("empty:%d",port.CellsAt(t,a+2))}else{got=fmt.Sprintf("%d,%d,%d,%d:%d",lx,ly,hx-lx,hy-ly,port.CellsAt(t,a+2))}
        };check("HTML clip-path: "+r.Name,got,r.Expected)
        if r.Name=="polygon winding"{check("HTML clip-path: winding property reaches paint",d.Value(byID(d,"probe"),"clip-path"),"polygon(evenodd,0 0,100% 0,100% 100%,0 100%)")}
      }
      for _,r:=range []struct{name,defs,css,want string}{
        {"SVG reference union",`<clipPath id="c"><rect width="30" height="40"/><circle cx="60" cy="20" r="15"/></clipPath>`,"clip-path:url(#c)","1"},
        {"SVG reference object box",`<clipPath id="c" clipPathUnits="objectBoundingBox"><rect width=".5" height="1"/></clipPath>`,"clip-path:url('#c')","1"},
        {"SVG normalized circle",`<clipPath id="c" clipPathUnits="objectBoundingBox"><circle cx=".5" cy=".5" r=".3"/></clipPath>`,"clip-path:url(#c)","1"},
        {"SVG normalized ellipse",`<clipPath id="c" clipPathUnits="objectBoundingBox"><ellipse cx=".5" cy=".5" rx=".3" ry=".2"/></clipPath>`,"clip-path:url(#c)","1"},
        {"SVG reference empty",`<clipPath id="c"></clipPath>`,"clip-path:url(#c)","1"},
        {"SVG reference missing control",`<clipPath id="other"><rect width="30" height="40"/></clipPath>`,"clip-path:url(#c)","0"},
        {"SVG reference wrong type control",`<rect id="c" width="30" height="40"/>`,"clip-path:url(#c)","0"},
        {"SVG zero geometry ignores normalized clip",`<clipPath id="c" clipPathUnits="objectBoundingBox"><rect width=".5" height="1"/></clipPath>`,"width:0;clip-path:url(#c)","0"},
      }{
        d:=eng.Expand(`<style>body{margin:0}#probe{position:absolute;left:20px;top:20px;width:80px;height:40px;background:red;`+r.css+`}</style><svg width="0" height="0" style="position:absolute"><defs>`+r.defs+`</defs></svg><div id=probe></div>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);count:=0;for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a){if displaylist.DlOp(t,a)==20{count++}};check("HTML clip-path: "+r.name,fmt.Sprint(count),r.want)
        if r.want=="1"{pdf:=eng.Emit(pr,d);check("HTML clip-path: PDF soft mask "+r.name,fmt.Sprint(bytes.Contains(readable(pdf),[]byte("/SMask"))),"true")}
      }
      for _,r:=range []struct{css,want string}{{"clip-path:inset(5px)","0"},{"clip-path:inset(5px);opacity:.5","1"}}{
        d:=eng.Expand(`<style>body{margin:0}div{width:80px;height:40px;background:red;`+r.css+`}</style><div></div>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);count:=0;for a:=int32(0);a<port.CellsLen(t);a=displaylist.DlNext(t,a){if displaylist.DlOp(t,a)==displaylist.DlGroup(){count++}};check("HTML clip-path: native opacity scope "+r.css,fmt.Sprint(count),r.want)
      }
    }

    // D1176: UI3 4.2/4.5; 26.6 LU, snapped line widths and independent
    // negative-offset clamps. Chrome computed values are checked separately.
    {
      cfg:=nomeapi.NewConfig();cfg.BaseURL="https://outlines.test/";cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(cfg)
      tapeOf:=func(css,html,extra string)*port.Cells{
        d:=eng.Expand(`<style>@font-face{font-family:A;src:url(a.ttf)}body{margin:0;font-family:A}#probe{position:absolute;left:20px;top:20px;width:40px;height:30px;font-size:20px;`+css+`}`+extra+`</style>`+html);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:300*64,FirstRoom:200*64,NextRoom:200*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t);return t
      }
      ad:=eng.Expand(`<style>#a{outline:auto;color:red}</style><div id=a></div>`);check("CSS outlines: auto expands style",ad.Value(byID(ad,"a"),"outline-style"),"auto")
      for _,form:=range []struct{css,style,color string}{
        {"outline:auto","auto","auto"},{"outline:4px auto","auto","auto"},
        {"outline:auto red","auto","red"},{"outline:solid auto","solid","auto"},
      }{d:=eng.Expand(`<style>#a{`+form.css+`}</style><div id=a></div>`);check("CSS outlines: shorthand style "+form.css,d.Value(byID(d,"a"),"outline-style"),form.style);check("CSS outlines: shorthand color "+form.css,d.Value(byID(d,"a"),"outline-color"),form.color)}
      bounds:=func(t *port.Cells,color int32)string{
        loX,loY,hiX,hiY:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30);found:=false
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)!=displaylist.DlFill()||displaylist.DlFillColour(t,at)!=color{continue};first:=displaylist.DlFillPathAt(t,at);k:=first+1
          for r:=int32(0);r<port.CellsAt(t,first);r++{n:=port.CellsAt(t,k);k++;for j:=int32(0);j<n;j++{x,y:=port.CellsAt(t,k),port.CellsAt(t,k+1);found=true;if x<loX{loX=x};if y<loY{loY=y};if x>hiX{hiX=x};if y>hiY{hiY=y};k+=2}}
        };if !found{return ""};return fmt.Sprintf("%d:%d,%d,%d,%d",color,loX,loY,hiX-loX,hiY-loY)
      }
      for _,r:=range []struct{name,css,want string}{
        {"none control","outline:none",""},
        {"solid shorthand","outline:3px solid red","-65536:1088,1088,2944,2304"},
        {"separate longhands","outline-style:solid;outline-width:4px;outline-color:red;outline-offset:2px","-65536:896,896,3328,2688"},
        {"positive offset","outline:3px solid red;outline-offset:5px","-65536:768,768,3584,2944"},
        {"negative offset","outline:3px solid red;outline-offset:-5px","-65536:1408,1408,2304,1664"},
        {"negative independent clamps","outline:3px solid red;outline-offset:-100px","-65536:2368,2048,384,384"},
        {"negative short dimension clamp","height:10px;outline:3px solid red;outline-offset:-100px","-65536:2368,1408,384,384"},
        {"thin","outline:thin solid red","-65536:1216,1216,2688,2048"},
        {"medium","outline:medium solid red","-65536:1088,1088,2944,2304"},
        {"thick","outline:thick solid red","-65536:960,960,3200,2560"},
        {"default medium","outline:solid red","-65536:1088,1088,2944,2304"},
        {"default currentcolor","color:red;outline:solid","-65536:1088,1088,2944,2304"},
        {"explicit currentcolor","color:blue;outline:3px solid currentColor","-16776961:1088,1088,2944,2304"},
        {"auto solid policy","outline:3px auto red","-65536:1088,1088,2944,2304"},
        {"auto keyword policy","color:red;outline:auto","-65536:1088,1088,2944,2304"},
        {"fractional width snaps down","outline:1.8px solid red","-65536:1216,1216,2688,2048"},
        {"positive hairline snaps up","outline:.5px solid red","-65536:1216,1216,2688,2048"},
        {"relative length","outline:.25em solid red","-65536:960,960,3200,2560"},
        {"grouped math","outline:calc((1em + 4px) / 4) solid red","-65536:896,896,3328,2688"},
        {"fractional offset","outline:3px solid red;outline-offset:2.5px","-65536:960,960,3200,2560"},
        {"negative fractional offset","outline:3px solid red;outline-offset:-2.5px","-65536:1216,1216,2688,2048"},
        {"positive fractional zero","outline:3px solid red;outline-offset:.5px","-65536:1024,1024,3072,2432"},
        {"negative fractional zero","outline:3px solid red;outline-offset:-.5px","-65536:1152,1152,2816,2176"},
        {"zero width control","outline:0 solid red",""},
        {"transparent control","outline:3px solid transparent",""},
        {"hidden control","visibility:hidden;outline:3px solid red",""},
        {"invalid negative width control","outline:-2px solid red",""},
        {"no inherited outline","outline:inherit",""},
        {"rounded outer bounds","border-radius:8px;outline:3px solid red","-65536:1088,1088,2944,2304"},
      }{color:=int32(-65536);if strings.HasPrefix(r.want,"-16776961:"){color=-16776961};check("CSS outlines: "+r.name,bounds(tapeOf(r.css,`<div id=probe></div>`,""),color),r.want)}
      for _,style:=range []string{"dotted","dashed","double","groove","ridge","inset","outset"}{
        t:=tapeOf("outline:6px "+style+" red",`<div id=probe></div>`,"");n:=0
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill(){n++}}
        check("CSS outlines: native style "+style,fmt.Sprint(n>0),"true")
      }
      {
        t:=tapeOf("outline:4px solid red",`<div id=probe><div style="position:absolute;left:-5px;top:-5px;width:50px;height:40px;background:blue"></div></div>`,"");red,blue:=int32(-1),int32(-1)
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill(){if displaylist.DlFillColour(t,at)==-65536{red=at};if displaylist.DlFillColour(t,at)==-16776961{blue=at}}}
        check("CSS outlines: outline phase follows child background",fmt.Sprint(blue>=0&&red>blue),"true")
      }
      {
        t:=tapeOf("outline:3px solid red;border-radius:8px",`<div id=probe></div>`,"")
        ink:=func(x,y float64)bool{for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)!=displaylist.DlFill()||displaylist.DlFillColour(t,at)!=-65536{continue};f:=displaylist.DlFillPathAt(t,at);p:=f+1;winding:=false
          for ring:=int32(0);ring<port.CellsAt(t,f);ring++{n:=port.CellsAt(t,p);p++;for j:=int32(0);j<n;j++{k:=(j+1)%n;ax,ay:=float64(port.CellsAt(t,p+j*2)),float64(port.CellsAt(t,p+j*2+1));bx,by:=float64(port.CellsAt(t,p+k*2)),float64(port.CellsAt(t,p+k*2+1));if (ay>y)!=(by>y)&&x<(bx-ax)*(y-ay)/(by-ay)+ax{winding=!winding}};p+=n*2};if winding{return true}};return false}
        check("CSS outlines: rounded ring and exterior corner",fmt.Sprint(ink(21.5*64,21.5*64),ink(19.5*64,19.5*64)),"true false")
      }
      for _,style:=range []string{"solid","double"}{
        t:=tapeOf("outline:6px "+style+" rgb(255 0 0 / .5)",`<div id=probe></div>`,"");n:=0
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill(){n++}}
        check("CSS outlines: uniform "+style+" uses one native alpha application",fmt.Sprint(n),"1")
      }
      check("CSS outlines: no layout contribution",bounds(tapeOf("outline:20px solid red;outline-offset:30px",`<div id=probe></div><div style="height:7px;width:11px;background:blue"></div>`,"#probe{position:static}"),-16776961),"-16776961:0,1920,704,448")
      check("CSS outlines: color parsing retains em offset",bounds(tapeOf("outline:3px solid red;outline-offset:.25em",`<div id=probe></div>`,""),-65536),"-65536:768,768,3584,2944")
      {d:=eng.Expand(`<style>#probe{outline:inherit;outline-color:red;outline-offset:inherit}</style><section style="font-size:40px;outline:.25em solid blue;outline-offset:.25em"><div id=probe></div></section>`);for _,r:=range []struct{prop,want string}{{"outline-style","solid"},{"outline-width",".25em"},{"outline-offset",".25em"}}{check("CSS outlines: inherited computed "+r.prop,d.Value(byID(d,"probe"),r.prop),r.want)}}
      check("CSS outlines: inherited relative lengths use declaring writers",bounds(tapeOf("outline:inherit;outline-color:red;outline-offset:inherit",`<section style="font-size:40px;outline:.25em solid blue;outline-offset:.25em"><div id=probe></div></section>`,""),-65536),"-65536:0,0,5120,4480")
      for _,mode:=range []string{"slice","clone"}{
        t:=tapeOf("",`<p><span style="outline:2px solid red;box-decoration-break:`+mode+`">AB AB AB</span></p>`,"p{margin:0;width:25px;font:10px/12px A}");n:=0
        for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)==displaylist.DlFill()&&displaylist.DlFillColour(t,at)==-65536{n++}}
        check("CSS outlines: ordinary inline fragment "+mode,fmt.Sprint(n>=2),"true")
      }
    }

	// D1178: CSS Text3 6.3/6.4. Expected line positions come from the
	// independently tested start/end/center geometry and slack/N arithmetic.
	// The same authored cases are observed through acceptance's Chrome CDP.
	{
		var rawCases []struct {Name string `json:"name"`;CSS string `json:"css"`;Mode string `json:"mode"`;Text string `json:"text"`;Markup string `json:"markup"`;ParentCSS string `json:"parent_css"`;ID string `json:"id"`;Font string `json:"font"`;Gaps []int `json:"gaps"`}
		bytes,err:=os.ReadFile(filepath.Dir(os.Args[1])+"/acceptance/aligninput/cases.json");if err!=nil{panic(err)};if err=json.Unmarshal(bytes,&rawCases);err!=nil{panic(err)}
		alignmentFonts:=map[string][]byte{"LiberationSansBold.ttf":realFont};for _,name:=range []string{"FeatureControls.ttf","NotoSansArabicSubset.ttf"}{data,readErr:=os.ReadFile(filepath.Join(os.Args[1],"..","fonts",name));if readErr!=nil{panic(readErr)};alignmentFonts[name]=data}
        alignmentEscape:=strings.NewReplacer("&","&amp;",`"`,"&quot;","<","&lt;",">","&gt;")
        latestIDs:=[]int32{}
        alignGlyphs:=func(font,css,content,parent string)[][]int32{
            if font==""{font="LiberationSansBold.ttf"};latestIDs=nil
			cfg:=nomeapi.NewConfig();cfg.BaseURL="https://example.org/alignment/";cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:alignmentFonts[font]}})
			e:=nomeapi.New(cfg);doc:=e.Expand(`<html><head><style>@font-face{font-family:Alignment;src:url(`+font+`)}html,body{margin:0;font:16px/20px Alignment;font-kerning:none;color:#000}body{display:contents}p{width:200px;margin:0}</style></head><body><div style="`+alignmentEscape.Replace(parent)+`"><p style="`+alignmentEscape.Replace(css)+`">`+content+`</p></div></body></html>`)
			doc.Resolve(e);p:=e.Project(doc,nomeapi.Medium{Inline:12800,FirstRoom:64000,NextRoom:64000});t:=port.NewCells();p.DisplayList(e,doc,0,t);rows:=map[int32][]int32{};ys:=[]int32{}
			for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)!=displaylist.DlGlyphs()&&displaylist.DlOp(t,at)!=29{continue};for k:=int32(0);k<displaylist.DlGlyphCount(t,at);k++{latestIDs=append(latestIDs,displaylist.DlGlyphId(t,at,k));y:=displaylist.DlGlyphY(t,at,k);if _,ok:=rows[y];!ok{ys=append(ys,y)};rows[y]=append(rows[y],displaylist.DlGlyphX(t,at,k))}}
			sort.Slice(ys,func(i,j int)bool{return ys[i]<ys[j]});out:=[][]int32{};for _,y:=range ys{xs:=rows[y];sort.Slice(xs,func(i,j int)bool{return xs[i]<xs[j]});out=append(out,xs)};return out
		}
		for _,item:=range rawCases{
			c:=item;content:=c.Text;if c.Markup!=""{content=c.Markup};got:=alignGlyphs(c.Font,c.CSS,content,c.ParentCSS);gotIDs:=append([]int32{},latestIDs...);left:=alignGlyphs(c.Font,c.CSS+`;text-align:left;text-align-last:auto`,content,c.ParentCSS);right:=alignGlyphs(c.Font,c.CSS+`;text-align:right;text-align-last:auto`,content,c.ParentCSS);label:="alignment: "+c.Name
            if strings.HasPrefix(c.Mode,"ligature-"){
                wantIDs:=[]int32{71,74};if c.Mode=="ligature-explicit"{wantIDs=[]int32{78}};if c.Mode=="ligature-required"{wantIDs=[]int32{33}}
                check(label+" glyphs",fmt.Sprint(gotIDs),fmt.Sprint(wantIDs))
                if c.Mode=="ligature-suppressed"{font:=alignmentFonts[c.Font];upem:=int64(metrics.UnitsPerEm(font));advance:=int32((int64(metrics.Advance(font,cmap.GlyphFor(font,'i')))*16*64+upem/2)/upem);check(label+" positions",fmt.Sprint(got),fmt.Sprint([][]int32{{0,12800-advance}}))}else{check(label+" positions",fmt.Sprint(got),fmt.Sprint(alignGlyphs(c.Font,c.CSS+`;text-align:center;text-align-last:auto`,content,c.ParentCSS)))}
                continue
            }
			if c.Mode=="last-end"{if len(got)<2||len(got)!=len(left)||len(got)!=len(right){check(label,fmt.Sprint(got),"multiple matching lines");continue};check(label+" soft lines",fmt.Sprint(got[:len(got)-1]),fmt.Sprint(left[:len(left)-1]));check(label+" terminal",fmt.Sprint(got[len(got)-1]),fmt.Sprint(right[len(right)-1]));continue}
			if c.Mode=="left"{check(label,fmt.Sprint(got),fmt.Sprint(left));continue};if c.Mode=="right"{check(label,fmt.Sprint(got),fmt.Sprint(right));continue};if c.Mode=="center"{check(label,fmt.Sprint(got),fmt.Sprint(alignGlyphs(c.Font,c.CSS+`;text-align:center;text-align-last:auto`,content,c.ParentCSS)));continue}
			if len(got)!=1||len(left)!=1||len(right)!=1||len(got[0])!=len(left[0])||len(right[0])!=len(left[0])||len(left[0])<2{check(label,fmt.Sprint(got),"one line with stable shaped units");continue}
			n:=len(left[0]);want:=append([]int32{},left[0]...);slack:=right[0][n-1]-left[0][n-1]
			if c.Mode=="mixed"{den:=int32(len(c.Gaps));for j:=1;j<n;j++{for pos,gap:=range c.Gaps{if gap<j{want[j]+=slack/den;if int32(pos)<slack%den{want[j]++}}}}}else if c.Mode=="word"{for j:=3;j<n;j++{want[j]+=slack}}else if c.Mode=="combining"{want[n-1]+=slack}else{den:=int32(n-1);for j:=1;j<n;j++{extra:=int32(j);if extra>slack%den{extra=slack%den};want[j]+=int32(j)*(slack/den)+extra}}
			check(label,fmt.Sprint(got[0]),fmt.Sprint(want))
		}
	}


    // D1179: CSS Values4 branching math and Gaps1 content-box percentages.
    // Authored expectations use each declared basis, independently observed
    // through the acceptance Chrome harness. Bounds are native layout units.
    {
        var layoutMathCases []struct{Name string `json:"name"`; CSS string `json:"css"`;ParentCSS string `json:"parent_css"`;Markup string `json:"markup"`;Rect [4]int32 `json:"rect"`;Blue [][4]int32 `json:"blue"`}
        data,err:=os.ReadFile(filepath.Dir(os.Args[1])+"/acceptance/layoutmathinput/cases.json");if err!=nil{panic(err)};if err=json.Unmarshal(data,&layoutMathCases);err!=nil{panic(err)}
        cfg:=nomeapi.NewConfig();cfg.BaseURL="https://layout-math.test/";cfg.Resolver("https",func(u string)resources.Outcome{return resources.Outcome{Kind:resources.Found,Bytes:realFont}});eng:=nomeapi.New(cfg)
        escape:=strings.NewReplacer("&","&amp;",`"`,"&quot;","<","&lt;",">","&gt;")
        rects:=func(t *port.Cells,color int32)[]string{out:=[]string{}
            for at:=int32(0);at<port.CellsLen(t);at=displaylist.DlNext(t,at){if displaylist.DlOp(t,at)!=displaylist.DlFill()||displaylist.DlFillColour(t,at)!=color{continue};first:=displaylist.DlFillPathAt(t,at);k:=first+1;loX,loY,hiX,hiY:=int32(1<<30),int32(1<<30),int32(-1<<30),int32(-1<<30)
                for ring:=int32(0);ring<port.CellsAt(t,first);ring++{n:=port.CellsAt(t,k);k++;for j:=int32(0);j<n;j++{x,y:=port.CellsAt(t,k),port.CellsAt(t,k+1);if x<loX{loX=x};if y<loY{loY=y};if x>hiX{hiX=x};if y>hiY{hiY=y};k+=2}}
                if hiX>=loX&&hiY>=loY{out=append(out,fmt.Sprintf("%d,%d,%d,%d",loX,loY,hiX-loX,hiY-loY))}
            };return out
        }
        wanted:=func(box [4]int32)string{return fmt.Sprintf("%d,%d,%d,%d",box[0]*64,box[1]*64,box[2]*64,box[3]*64)}
        for _,c:=range layoutMathCases{
            attrs:=`class="probe" style="`+escape.Replace(c.CSS)+`"`;markup:=c.Markup;if markup==""{markup=`<div {probe}></div>`};markup=strings.ReplaceAll(markup,"{probe}",attrs)
            d:=eng.Expand(`<html><head><style>@font-face{font-family:LayoutMath;src:url(a.ttf)}html,body{margin:0;width:4000px;font:16px/20px LayoutMath;font-kerning:none}section{margin:0}.probe{background:red}</style></head><body><section style="`+escape.Replace(c.ParentCSS)+`">`+markup+`</section></body></html>`);d.Resolve(eng);pr:=eng.Project(d,nomeapi.Medium{Inline:4000*64,FirstRoom:4000*64,NextRoom:4000*64});t:=port.NewCells();pr.DisplayList(eng,d,0,t)
            want:=[]string{};if c.Rect[2]>0&&c.Rect[3]>0{want=append(want,wanted(c.Rect))};check("layout math: "+c.Name+" box",fmt.Sprint(rects(t,-65536)),fmt.Sprint(want))
            if c.Blue!=nil{blue:=[]string{};for _,box:=range c.Blue{blue=append(blue,wanted(box))};check("layout math: "+c.Name+" children",fmt.Sprint(rects(t,-16776961)),fmt.Sprint(blue))}
        }
    }

    // D1180: Counter Styles3 algorithms/descriptor order, independent of
    // the production registry. The same authored strings are observed by
    // the acceptance CDP harness's generated accessibility nodes.
    {
        var namedCases []struct{Name string `json:"name"`;CSS string `json:"css"`;Body string `json:"body"`;Asks []string `json:"asks"`;Expected []string `json:"expected"`}
        data,err:=os.ReadFile(filepath.Dir(os.Args[1])+"/acceptance/counterinput/cases.json");if err!=nil{panic(err)};if err=json.Unmarshal(data,&namedCases);err!=nil{panic(err)}
        for _,c:=range namedCases{
            eng:=nomeapi.New(nil);doc:=eng.Expand(`<html><head><style>`+c.CSS+`</style></head><body>`+c.Body+`</body></html>`);pgen,pan:=func()(p *port.Cells,pan string){defer func(){if r:=recover();r!=nil{pan="panic: "+fmt.Sprint(r)}}();p=doc.Generated(eng);return}()
            for i,ask:=range c.Asks{
                pair:=strings.Split(ask,":");el:=byID(doc,pair[0]);slot:=boxtree.PgBefore();if pair[1]=="marker"{slot=boxtree.PgMarker()};if pair[1]=="after"{slot=boxtree.PgAfter()}
                base:=el*boxtree.PgStride()+slot*boxtree.PgSize();got:=pan;if pan==""&&el>=0{if nd:=port.CellsAt(pgen,base+2)-1;nd>=0{start:=dom.NodeAt(doc.Nodes,nd,dom.NfStart());span:=dom.NodeAt(doc.Nodes,nd,dom.NfSpan());for k:=int32(0);k<span;k++{got+=string(rune(port.CellsAt(doc.Text,start+k)))}}}
                check("named counter style: "+c.Name+" "+ask,got,c.Expected[i])
            }
        }
    }

    // D1200: another constructor cannot replace an existing Go execution.
    {
        source:=`<!doctype html><html lang=en><title>Context</title><style>@page{size:100px 80px;margin:0}#ctx{-nome-inset-inside:23px}</style><p id=ctx>context</p></html>`
        medium:=nomeapi.Medium{Inline:19200,FirstRoom:12800,NextRoom:16000}
        config:=func(up,ext string,bound int32)*nomeapi.Config{return nomeapi.NewConfig().Setting("conformance","none").Setting("pdf-ua","no").Setting("imposition","cut").Setting("n-up",up).Setting("extensions",ext).Setting("duplex","simplex").Setting("font-sources","bundled").Limit("stage-ms",300000).Limit("pages",1000).Limit("nodes",bound)}
        first:=nomeapi.New(config("4","on",20000));document:=first.Expand(source)
        before:=first.Render(source,medium)
        nomeapi.New(config("1","off",0))
        check("Go execution context: document keeps extension lookup",document.Value(byID(document,"ctx"),"-nome-inset-inside"),"23px")
        actual:=func()(result string){defer func(){if r:=recover();r!=nil{result=fmt.Sprint(r)}}();return fmt.Sprint(bytes.Equal(before,first.Render(source,medium)))}()
        check("Go execution context: render keeps settings and limits",actual,"true")
    }

	total := pass + fail
	fmt.Printf("  engine: %d of %d (%.1f%%)\n", pass, total,
		100*float64(pass)/float64(total))
	if fail > 0 {
		os.Exit(1)
	}

}

// --- small helpers the checks share -----------------------------------------

// imageInOf is `ImageIn`'s answer for the first `background-image` layer,
// as one string.
func imageInOf(d *nomeapi.Document, id string) string {
	w, h, ok := d.ImageIn(byID(d, id), "background-image", 0)
	return fmt.Sprintf("%d %d %v", w, h, ok)
}

// recordingProvider is the embedder's half, writing down what it was asked
// and what it was given back so the ORDER can be checked rather than only
// the count.
type recordingProvider struct{ log *[]string }

func (p *recordingProvider) Acquire(key string, options any) any {
	*p.log = append(*p.log, "acquire", key, fmt.Sprint(options))
	return key + "/" + fmt.Sprint(options)
}

func (p *recordingProvider) Release(thing any) {
	*p.log = append(*p.log, "release", fmt.Sprint(thing))
}

// byID2 finds an element by TAG name, for the expander rows where the
// element has no id to be found by.
func byID2(d *nomeapi.Document, tag string) int32 {
	for _, el := range d.Elements() {
		if d.TagName(el) == tag {
			return el
		}
	}
	return -1
}

func byID(d *nomeapi.Document, want string) int32 {
	for _, el := range d.Elements() {
		if attrOf(d, el, "id") == want {
			return el
		}
	}
	return -1
}

func attrOf(d *nomeapi.Document, el int32, name string) string {
	return d.Attr(el, name)
}

func shadowText(d *nomeapi.Document, el int32) string {
	return d.ShadowText(el)
}

func firstText(d *nomeapi.Document, el int32) string {
	return d.ChildText(el)
}

// pngOrJpeg is the width of the image a property's first layer names, which
// is enough to say WHICH of two pictures was taken without a second row.
func pngOrJpeg(d *nomeapi.Document, el int32, prop string) int32 {
	w, _, _ := d.ImageIn(el, prop, 0)
	return w
}

// oneSfnt is the smallest font with a readable `head`: a TrueType version
// tag, a one-entry table directory and a `head` table whose only field that
// matters here is `unitsPerEm`.
//
// A REAL FONT WOULD BE A CORPUS AND THIS IS A GATE ABOUT THE PHASE. What is
// under test is that the bytes were fetched, recognised and measured -- the
// fonts themselves are `bb metrics`' and `bb woff`'s subject, against real
// files.
// oneSfnt is the smallest face `fa-admit` takes (D1202): seven tables in tag
// order -- an empty cmap, an empty glyf, head carrying `upem`, hhea and maxp
// naming one glyph and one long metric, an hmtx of advance 0 and a two-entry
// loca. Until D1202 it was a head table alone, which admission now refuses
// (a reader of hhea, maxp or hmtx would have nothing to read); every number
// a reader takes from it is still nought but the units per em.
func oneSfnt(upem int32) []byte {
	head := make([]byte, 54)
	head[0], head[3] = 0, 1 // version 1.0
	head[18] = byte(upem >> 8)
	head[19] = byte(upem)
	hhea := make([]byte, 36)
	hhea[0], hhea[3] = 0, 1
	hhea[35] = 1 // numberOfHMetrics
	tables := []struct {
		tag  string
		data []byte
	}{
		{"cmap", []byte{0, 0, 0, 0}},
		{"glyf", nil},
		{"head", head},
		{"hhea", hhea},
		{"hmtx", []byte{0, 0, 0, 0}},
		{"loca", []byte{0, 0, 0, 0}},
		{"maxp", []byte{0, 0, 0x50, 0, 0, 1}},
	}
	b := []byte{0, 1, 0, 0, 0, byte(len(tables)), 0, 0, 0, 0, 0, 0}
	at := 12 + 16*len(tables)
	var body []byte
	for _, t := range tables {
		off := at + len(body)
		b = append(b, t.tag...)
		b = append(b, 0, 0, 0, 0)
		b = append(b, byte(off>>24), byte(off>>16), byte(off>>8), byte(off))
		b = append(b, 0, 0, byte(len(t.data)>>8), byte(len(t.data)))
		body = append(body, t.data...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	return append(b, body...)
}

// onePNG is the smallest PNG with a readable header: the signature and an
// IHDR. NOT A PICTURE -- what is under test is the reader's arithmetic, and
// a real image would only add bytes nothing here looks at.
func onePNG(w, h int32) []byte {
	b := []byte{137, 'P', 'N', 'G', 13, 10, 26, 10}
	ihdr := []byte{'I', 'H', 'D', 'R',
		byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w),
		byte(h >> 24), byte(h >> 16), byte(h >> 8), byte(h),
		8, 0, 0, 0, 0}
	b = append(b, 0, 0, 0, 13)
	b = append(b, ihdr...)
	sum := crc32.ChecksumIEEE(ihdr)
	return append(b, byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
}

// tinyPNG is a WHOLE PNG -- signature, IHDR, one IDAT and IEND, every CRC right
// -- of `w` by `h` pixels in colour type `colour` at eight bits, every row filtered
// `None` and every sample a ramp so no two rows compress alike. `onePNG` above is a
// header alone, which is enough to measure and not enough to draw.
func tinyPNG(w, h int32, colour byte) []byte {
	channels := map[byte]int32{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[colour]
	var raw bytes.Buffer
	for y := int32(0); y < h; y++ {
		raw.WriteByte(0)
		for x := int32(0); x < w*channels; x++ {
			raw.WriteByte(byte((x*31 + y*7) & 0xFF))
		}
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(raw.Bytes())
	zw.Close()
	chunk := func(tag string, data []byte) []byte {
		out := []byte{byte(len(data) >> 24), byte(len(data) >> 16),
			byte(len(data) >> 8), byte(len(data))}
		body := append([]byte(tag), data...)
		out = append(out, body...)
		sum := crc32.ChecksumIEEE(body)
		return append(out, byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
	}
	ihdr := []byte{byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w),
		byte(h >> 24), byte(h >> 16), byte(h >> 8), byte(h), 8, colour, 0, 0, 0}
	b := []byte{137, 'P', 'N', 'G', 13, 10, 26, 10}
	b = append(b, chunk("IHDR", ihdr)...)
	b = append(b, chunk("IDAT", z.Bytes())...)
	return append(b, chunk("IEND", nil)...)
}

// pngIDAT is a PNG's IDAT data, which is what a pass-through stream must equal.
func pngIDAT(b []byte) []byte {
	at := 8
	for at+8 <= len(b) {
		n := int(b[at])<<24 | int(b[at+1])<<16 | int(b[at+2])<<8 | int(b[at+3])
		if string(b[at+4:at+8]) == "IDAT" {
			return b[at+8 : at+8+n]
		}
		at += 12 + n
	}
	return nil
}

// oneJPEG is SOI and a baseline frame header, which is where a JPEG keeps
// its size -- HEIGHT FIRST, which §B.2.2 says and nobody remembers.
func oneJPEG(w, h int32) []byte {
	return []byte{0xFF, 0xD8, 0xFF, 0xC0, 0, 11, 8,
		byte(h >> 8), byte(h), byte(w >> 8), byte(w), 1, 0, 0x11, 0}
}

// readable is a PDF with every FlateDecode stream that is not an image
// inflated in place, its `/Filter` dropped and its `/Length` the inflated one --
// the file a row can search for operators in. The cross-reference table is
// left as it was, so this is a thing to READ and not a file to open. A stream
// that does not inflate is left compressed, so the row that wanted its
// operators fails rather than this.
//
// A STREAM'S DICTIONARY MAY HOLD DICTIONARIES -- a form's `/Group` and
// `/Resources` (D919) -- so it is found by walking back from `>>\nstream\n` to
// the `<<` that balances it, which a regular expression cannot do.
// readable is a PDF with its FlateDecode streams inflated in place and its text
// segments written back out a glyph at a time (`perGlyph`, D1099).
func readable(pdf []byte) []byte { return perGlyph(inflated(pdf)) }

func inflated(pdf []byte) []byte {
	length := regexp.MustCompile(`/Length (\d+)`)
	var out bytes.Buffer
	at := 0
	var dicts [][]int
	tail := []byte(">>\nstream\n")
	for from := 0; ; {
		k := bytes.Index(pdf[from:], tail)
		if k < 0 {
			break
		}
		end := from + k
		depth, i := 1, end-1
		for ; i > 0 && depth > 0; i-- {
			if pdf[i-1] == '>' && pdf[i] == '>' {
				depth++
				i--
			} else if pdf[i-1] == '<' && pdf[i] == '<' {
				depth--
				i--
			}
		}
		if depth == 0 {
			dicts = append(dicts, []int{i + 1, end + len(tail), i + 3, end})
		}
		from = end + len(tail)
	}
	for _, m := range dicts {
		if m[0] < at {
			continue
		}
		body := string(pdf[m[2]:m[3]])
		lm := length.FindStringSubmatchIndex(body)
		if !strings.Contains(body, "/Filter /FlateDecode") ||
			strings.Contains(body, "/Image") || lm == nil {
			continue
		}
		n, _ := strconv.Atoi(body[lm[2]:lm[3]])
		if m[1]+n > len(pdf) {
			continue
		}
		zr, err := zlib.NewReader(bytes.NewReader(pdf[m[1] : m[1]+n]))
		if err != nil {
			continue
		}
		plain, err := io.ReadAll(zr)
		if err != nil {
			continue
		}
		body = body[:lm[0]] + "/Length " + strconv.Itoa(len(plain)) + body[lm[1]:]
		body = strings.Replace(body, "/Filter /FlateDecode ", "", 1)
		out.Write(pdf[at:m[0]])
		if strings.Contains(body, "/Type /ObjStm") {
			firstMatch := regexp.MustCompile(`/First (\d+)`).FindStringSubmatch(body)
			first, _ := strconv.Atoi(firstMatch[1])
			pairs := strings.Fields(string(plain[:first]))
			for i := 0; i < len(pairs); i += 2 {
				start, _ := strconv.Atoi(pairs[i+1])
				end := len(plain) - first
				if i+3 < len(pairs) {
					end, _ = strconv.Atoi(pairs[i+3])
				}
				fmt.Fprintf(&out, "%s 0 obj\n%s\nendobj\n", pairs[i], plain[first+start:first+end])
			}
		} else {
			out.WriteString("<<" + body + ">>\nstream\n")
			out.Write(plain)
		}
		at = m[1] + n
	}
	out.Write(pdf[at:])
	return out.Bytes()
}

// perGlyph is a readable PDF with every text segment written back out as ONE
// `Tm` AND ONE `Tj` A GLYPH -- the form every glyph had until D1099, and the
// form the rows below were written against. Since D1099 a segment is
// `1 0 0 1 x y Tm[<g1g2>n<g3>...]TJ`: a glyph after the first is placed by
// the `/W` width of the one before it less the number between them, in
// thousandths of the `Tf` size (ISO 32000-1 §9.4.4). This walks that
// arithmetic EXACTLY (rationals, the `/W` read from the file itself) and
// rounds each glyph's x to the nearest layout unit (3/256 of a point) -- the
// grid every x nome writes is on. A pen more than a thousandth of a point off
// that grid is written as `OFF-GRID`, so a wrong width or number fails the
// rows rather than being rounded away.
func perGlyph(pdf []byte) []byte {
	widths := map[string]map[int]*big.Rat{}
	dws := map[string]*big.Rat{}
	objAt := func(n string) string {
		i := bytes.Index(pdf, []byte("\n"+n+" 0 obj\n"))
		if i < 0 {
			return ""
		}
		j := bytes.Index(pdf[i:], []byte("\nendobj\n"))
		if j < 0 {
			return ""
		}
		return string(pdf[i : i+j])
	}
	for _, fd := range regexp.MustCompile(`/Font << ([^>]*)>>`).FindAllSubmatch(pdf, -1) {
		for _, m := range regexp.MustCompile(`/(F\d+) (\d+) 0 R`).FindAllStringSubmatch(string(fd[1]), -1) {
			if _, ok := widths[m[1]]; ok {
				continue
			}
			d := regexp.MustCompile(`/DescendantFonts \[ (\d+) 0 R`).FindStringSubmatch(objAt(m[2]))
			if d == nil {
				continue
			}
			cid := objAt(d[1])
			w := map[int]*big.Rat{}
			dw := big.NewRat(1000, 1)
			if x := regexp.MustCompile(`/DW (\d+)`).FindStringSubmatch(cid); x != nil {
				dw.SetString(x[1])
			}
			if x := regexp.MustCompile(`/W \[((?: \d+ \[[ \d.]*\])*) \]`).FindStringSubmatch(cid); x != nil {
				for _, g := range regexp.MustCompile(`(\d+) \[([ \d.]*)\]`).FindAllStringSubmatch(x[1], -1) {
					c, _ := strconv.Atoi(g[1])
					for k, v := range strings.Fields(g[2]) {
						r, _ := new(big.Rat).SetString(v)
						w[c+k] = r
					}
				}
			}
			widths[m[1]], dws[m[1]] = w, dw
		}
	}
	lu := func(v *big.Rat) (string, bool) {
		u := new(big.Rat).Mul(v, big.NewRat(256, 3))
		n := new(big.Int).Quo(new(big.Int).Add(new(big.Int).Mul(u.Num(), big.NewInt(2)), u.Denom()),
			new(big.Int).Mul(u.Denom(), big.NewInt(2)))
		if u.Sign() < 0 {
			n = new(big.Int).Neg(new(big.Int).Quo(new(big.Int).Add(new(big.Int).Mul(new(big.Int).Neg(u.Num()), big.NewInt(2)), u.Denom()),
				new(big.Int).Mul(u.Denom(), big.NewInt(2))))
		}
		on := new(big.Rat).SetFrac(new(big.Int).Mul(n, big.NewInt(3)), big.NewInt(256))
		off := new(big.Rat).Sub(on, v)
		ok := new(big.Rat).Abs(off).Cmp(big.NewRat(1, 1000)) < 0
		s := on.FloatString(8)
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		if s == "-0" {
			s = "0"
		}
		return s, ok
	}
	tok := regexp.MustCompile(`/(F\d+) ([0-9.]+) Tf\n|1 0 0 1 (-?[0-9.]+) (-?[0-9.]+) Tm\[([^\]]*)\]TJ\n`)
	font, size := "", new(big.Rat)
	var out bytes.Buffer
	at := 0
	for _, m := range tok.FindAllSubmatchIndex(pdf, -1) {
		if m[2] >= 0 {
			font = string(pdf[m[2]:m[3]])
			size.SetString(string(pdf[m[4]:m[5]]))
			continue
		}
		out.Write(pdf[at:m[0]])
		at = m[1]
		x, _ := new(big.Rat).SetString(string(pdf[m[6]:m[7]]))
		y := string(pdf[m[8]:m[9]])
		arr := string(pdf[m[10]:m[11]])
		for _, part := range regexp.MustCompile(`<([0-9A-F]*)>|(-?[0-9.]+)`).FindAllStringSubmatch(arr, -1) {
			if part[1] == "" && part[2] != "" {
				n, _ := new(big.Rat).SetString(part[2])
				x.Sub(x, new(big.Rat).Mul(n, new(big.Rat).Quo(size, big.NewRat(1000, 1))))
				continue
			}
			for k := 0; k+4 <= len(part[1]); k += 4 {
				g, _ := strconv.ParseInt(part[1][k:k+4], 16, 32)
				xs, ok := lu(x)
				if !ok {
					xs = "OFF-GRID"
				}
				out.WriteString("1 0 0 1 " + xs + " " + y + " Tm\n<" + part[1][k:k+4] + "> Tj\n")
				w, has := widths[font][int(g)]
				if !has {
					w = dws[font]
					if w == nil {
						w = big.NewRat(1000, 1)
					}
				}
				x.Add(x, new(big.Rat).Mul(w, new(big.Rat).Quo(size, big.NewRat(1000, 1))))
			}
		}
	}
	out.Write(pdf[at:])
	return out.Bytes()
}

// buildPNG is an 8-bit PNG of any colour type, with a palette and a `tRNS` when
// given, and Adam7-interlaced when asked -- every CRC right. `pix` is a sample:
// channel c of pixel (x, y), or the palette index for colour type 3.
func buildPNG(w, h int, colour byte, interlace bool, plte, trns []byte,
	pix func(x, y, c int) byte) []byte {
	return buildPNGDepth(w, h, colour, 8, interlace, plte, trns, pix)
}

// buildPNGDepth is buildPNG at 8 or 16 bits; at 16 each sample is `pix` in the
// high byte and its complement in the low, so the two bytes are never equal.
func buildPNGDepth(w, h int, colour, depth byte, interlace bool, plte,
	trns []byte, pix func(x, y, c int) byte) []byte {
	channels := map[byte]int{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[colour]
	var raw bytes.Buffer
	rows := func(x0, y0, dx, dy int) {
		for y := y0; y < h; y += dy {
			if x0 >= w {
				return
			}
			raw.WriteByte(0)
			for x := x0; x < w; x += dx {
				for c := 0; c < channels; c++ {
					raw.WriteByte(pix(x, y, c))
					if depth == 16 {
						raw.WriteByte(^pix(x, y, c))
					}
				}
			}
		}
	}
	if interlace {
		for _, p := range [][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8},
			{2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}} {
			rows(p[0], p[1], p[2], p[3])
		}
	} else {
		rows(0, 0, 1, 1)
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(raw.Bytes())
	zw.Close()
	chunk := func(tag string, data []byte) []byte {
		out := []byte{byte(len(data) >> 24), byte(len(data) >> 16),
			byte(len(data) >> 8), byte(len(data))}
		body := append([]byte(tag), data...)
		out = append(out, body...)
		sum := crc32.ChecksumIEEE(body)
		return append(out, byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
	}
	il := byte(0)
	if interlace {
		il = 1
	}
	ihdr := []byte{byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w),
		byte(h >> 24), byte(h >> 16), byte(h >> 8), byte(h), depth, colour, 0, 0, il}
	b := []byte{137, 'P', 'N', 'G', 13, 10, 26, 10}
	b = append(b, chunk("IHDR", ihdr)...)
	if plte != nil {
		b = append(b, chunk("PLTE", plte)...)
	}
	if trns != nil {
		b = append(b, chunk("tRNS", trns)...)
	}
	b = append(b, chunk("IDAT", z.Bytes())...)
	return append(b, chunk("IEND", nil)...)
}

// pdfImage is one image XObject: its dictionary and its stream inflated.
type pdfImage struct {
	dict  string
	raw   []byte
	plain []byte
}

// imagesOf is every image XObject in a file, in file order, each stream
// inflated by Go's zlib -- an inflater that is not nome's.
func imagesOf(pdf []byte) []pdfImage {
	var out []pdfImage
	length := regexp.MustCompile(`/Length (\d+)`)
	at := 0
	for {
		i := bytes.Index(pdf[at:], []byte("/Subtype /Image"))
		if i < 0 {
			return out
		}
		i += at
		start := bytes.LastIndex(pdf[:i], []byte(" obj\n"))
		st := bytes.Index(pdf[i:], []byte(">>\nstream\n"))
		if start < 0 || st < 0 {
			return out
		}
		dict := string(pdf[start : i+st])
		body := i + st + len(">>\nstream\n")
		m := length.FindStringSubmatch(dict)
		n := 0
		if m != nil {
			n, _ = strconv.Atoi(m[1])
		}
		var raw, plain []byte
		if body+n <= len(pdf) {
			raw = pdf[body : body+n]
			if zr, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
				plain, _ = io.ReadAll(zr)
			}
		}
		out = append(out, pdfImage{dict, raw, plain})
		at = body + n
	}
}

// splitImages is the colour image (the one naming a mask) and its mask.
func splitImages(imgs []pdfImage) (*pdfImage, *pdfImage) {
	var colour, mask *pdfImage
	for k := range imgs {
		if strings.Contains(imgs[k].dict, "/SMask") {
			colour = &imgs[k]
		} else {
			mask = &imgs[k]
		}
	}
	return colour, mask
}

func pdfWideText(s string) string {
	var out strings.Builder
	out.WriteString("<FEFF")
	for _, cp := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&out, "%04X", cp)
	}
	out.WriteByte('>')
	return out.String()
}
