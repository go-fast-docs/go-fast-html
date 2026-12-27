# go-fast-html

Reads web pages, Markdown, e-books, tables, notebooks, data files and subtitles into structured documents. It has its own HTML5 parser, and uses the standard library and go-fast-core only.

**Status: v0.21.0 (2026-12-27), on go-fast-core v0.19.0 (schema 0.5).** The module is before v1.0: a minor version may change the Go API. What changed in each release is in [CHANGELOG.md](CHANGELOG.md), and what is not yet released in [`changelog.d`](changelog.d).

## What it reads

| Files | |
|---|---|
| HTML, XHTML | [read as browsers read them](docs/html.md), broken markup included |
| Markdown, plain text | [CommonMark and GitHub's tables](docs/markdown.md), front matter as metadata |
| EPUB, MHTML | [a part for each chapter](docs/epub.md); pages saved as one file |
| CSV, TSV | [one table, each row with its place](docs/data.md) |
| Jupyter notebooks, JSON, YAML | [cut along their structure](docs/data.md), records as tables |
| SRT, WebVTT | [subtitles with their times](docs/subtitles.md) |

To read files of every format, archives among them, use [gofast](https://github.com/go-fast-docs/go-fast), the command and package that bring the libraries of the series together.

## Use it from Go

```sh
go get github.com/go-fast-docs/go-fast-html
```

```go
import "github.com/go-fast-docs/go-fast-html" // package gofasthtml

doc, err := gofasthtml.ExtractFile(ctx, "page.html", nil)
if err != nil {
	return err
}
fmt.Print(doc.Markdown())
```

The format is told by the name and then by the content; `Extractor.Format` sets it ([How the format is decided](docs/formats.md)).

It needs Go 1.26 or later. The document is the same for every library of the series; [go-fast-core](https://github.com/go-fast-docs/go-fast-core) says what it holds.

## Use the command

```sh
go install github.com/go-fast-docs/go-fast-html/cmd/gofasthtml@latest

gofasthtml page.html                          # JSON
gofasthtml -format markdown book.epub
curl -s https://example.com | gofasthtml -as html -format text -
```

| Option | |
|---|---|
| `-format` | `json` (the default), `markdown`, `html` or `text` |
| `-o FILE` | write to a file |
| `-as` | the format of the input, where the name does not tell it |
| `-parts 2-5` | only these chapters of an EPUB, by number |
| `-images` | `meta` (the default): a block for each picture. `data`: the bytes too, in JSON. `files`: pictures saved to files that the output links to. `none`: no pictures |
| `-spans` | bold, italic and links as spans in JSON; Markdown and HTML have them anyway |
| `-exclude-display` | leave out what the file declares hidden or drawn with no ink |
| `-exclude-notes` | leave out comments, deleted text and other notes |
| `-stored` | include what the file keeps but shows nowhere (scripts, styles, comments) |
| `-charset` | the character set, where the file declares none |
| `-timeout 10s` | the longest one file may take (30 s by default) |

`gofasthtml -h` lists every option, and [The command](docs/command.md) explains them.

## What to know first

- **Every block can be cited** by its bytes in the file, and by the `id` of its element where it has one.
- **Scripts are not run.** A page that a script fills is read as it is in the file.
- **Text whose character set cannot be told is refused**, not guessed (`ErrEncodingUnknown`); give the set with `Extractor.Charset`. UTF-8 needs nothing.
- **Damage is a warning, not an error.** What can be read is returned, and `Warnings` say what could not.
- **Hidden content is given, and marked.** What the file declares not shown carries `Display`, and can be left out. Nothing is judged from how it looks.
- **Nothing is run and nothing is fetched**, and there is no OCR.

## Limits

What a file may cost is bounded, and a document that reaches a limit is cut there, with the warning `limit.exceeded`. By default a file may be 256 MiB large (`Limits.MaxInputBytes`) and hold 256 MiB of text and 8 times its own size (`Limits.MaxTextBytes`). [Limits](docs/limits.md) lists the others. The library sets no limit of time: give `Extract` a context with a deadline where strangers send the files. [SECURITY.md](SECURITY.md) says what is promised about such files.

## Speed

In [the comparison of the series](https://github.com/go-fast-docs/go-fast/blob/main/bench/speed-2026-12-26/REPORT.md) (2026-12-26), reading the text of the web pages took 1.80 s with one worker and 0.26 s with 24. selectolax took 3.89 and 2.61 s, Kreuzberg 8.68 and 0.75 s. [Speed and memory](docs/speed.md) has more, and how to trade memory for time.

## Documentation

- [The command](docs/command.md)
- [HTML](docs/html.md): encodings, the parser, what each element becomes
- [Markdown and plain text](docs/markdown.md)
- [Tables, notebooks, JSON and YAML](docs/data.md)
- [EPUB and saved web pages](docs/epub.md)
- [Subtitles](docs/subtitles.md)
- [What the file declares](docs/display.md) about what is shown
- [Warnings and errors](docs/warnings.md)
- [Limits](docs/limits.md), and what is not read

The documentation of each function is on [pkg.go.dev](https://pkg.go.dev/github.com/go-fast-docs/go-fast-html).

## Licence

Apache License 2.0, see [LICENSE](LICENSE), with the credits to keep in [NOTICE](NOTICE). Releases up to v0.20.3 were published under the MIT License and stay under it. The licence does not cover the go-fast name and logo: [TRADEMARKS.md](https://github.com/go-fast-docs/go-fast/blob/main/TRADEMARKS.md) says what they may be used for. The table of named characters is from the WHATWG HTML Living Standard, through go-fast-core, whose NOTICE has its terms.
