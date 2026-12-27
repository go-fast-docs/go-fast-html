# The command

The command `cmd/gofasthtml` prints JSON, Markdown, HTML or text for files, directories and standard input (`-`); `-as html|xhtml|md|txt|epub|csv|tsv|ipynb|json|yaml|mht|srt|vtt` sets the format, and `-delimiter`, `-header` and `-no-quotes` set `Extractor.Delimiter`, `Extractor.Header` and `Extractor.NoQuotes`. A document an EPUB or MHTML file holds is read if it is HTML, XHTML, Markdown, plain text or EPUB, by its media type; anything else is listed only (`child.unsupported`): the umbrella command `gofast` of [go-fast](https://github.com/go-fast-docs/go-fast) reads documents with files of other formats in them. It offers the render flags every go-fast command shares; they affect Markdown, HTML and text only, for the document and an EPUB's documents alike, and JSON always has everything:

| Flag | Effect in Markdown, HTML and text |
|---|---|
| `-furniture` | include running headers and footers |
| `-stored[=kinds]` | include stored data (data the file keeps but shows nowhere): all of it (`-stored`, `=true`, `=all`), or with `=kinds` (comma or `+`) only those kinds, wherever they are; `=false` or `=` turn it off. The kinds are core's `gofastcore.StoredKindNames()` (such as `markup_comment`, `macro`, `stylesheet`, `manifest_item`); any other name is an error listing them (exit status 2) |
| `-part-markers` | put a line before each part saying which part it is |
| `-loc-markers` | put a line before each block that has a place saying where it is in the source, its part and its location as the JSON gives it (`<!-- loc body 1 offset=1234 length=310 -->` in Markdown, `[loc ...]` in text), so that a chunk keeps its citation; in HTML these are data attributes of the block's element |
| `-fragment` | in HTML only: write one `<article>` to put into another page, not a page of its own |
| `-children` (default true) | include embedded documents (an EPUB's documents beside its chapters, an MHTML file's frames and other parts), each after a line naming it (`[child 1: name]` in text); `-children=false` leaves them out; `-children=separate` writes each, in every format, as a document of its own after its parent, its `source.origin` saying where it stands |
| `-emphasis` (default true) | in Markdown and HTML, write bold, italic, struck out, code, superscript and subscript text as such, and in Markdown escape the characters of the text that would be read as markup within a line; `-emphasis=false` leaves both out and keeps the links |
| `-exclude-display[=reasons]` | leave out what the file declares not displayed: all of it (alone, `=true` or `=all`), or only the reasons named (`=hidden`, `=no_ink`, `=hidden,no_ink`); `=false` or `=` is off, and any other value is an error |
| `-exclude-notes[=kinds]` | in Markdown, HTML and text, leave out notes: comments, text that tracked changes removed, speaker's notes and the rest, or only the kinds named (`=comment,deletion`); JSON always has everything |

`-spans` reports bold, italic and the like, and links, as spans; it is on for Markdown and HTML, which write them, unless `-spans=false` is given. `-images files` saves the pictures a file holds to files, which Markdown, HTML and JSON (`src`) link to: in the folder `-images-dir` names, which stands for `-images files`, or beside the output, `report.images` for `-o report.md`. A picture has one file, named after its bytes, and nothing in the folder is ever replaced (go-fast-core's documentation, Images). A relative address is a link in Markdown if the picture lies beside the page, below its folder, from the output or the working directory; otherwise the picture has no address. A picture with no file and no address is the comment `<!-- image -->` in Markdown, with its alternative text on the next line, as a link where the picture stands in one.

| Flag | Effect |
|---|---|
| `-format` | what to print: `json` (the default), `markdown`, `html` or `text` |
| `-parts` | chapters of an EPUB to read, by number: `3`, or `2-5` |
| `-max-input-bytes`, `-max-decoded-bytes`, `-max-text-bytes`, `-max-archive-members`, `-max-depth` | the limits of those names ([Limits](limits.md)); `0` is the default, and `-1` no limit, but for `-max-depth` |
| `-quiet` | say nothing about files that were read; failures are still reported |
| `-version` | print the version and exit |

`-timeout` is the longest one file may take, with the files embedded in it (a duration such as `10s`; 30s by default, `0` for no limit): one that takes longer fails with a line that names it and the limit, nothing of it is written, and the next is read. The default comes from measurement: on a Raspberry Pi 4 with 2 GB the slowest legitimate file that fitted in its memory took 23.8 s beside other work; a PDF report of 423 MB, read there with `GOMEMLIMIT=1000MiB`, took 36.7 s and needs a longer `-timeout` on such a board. The time of standard input counts from its end.

This library produces no running headers and footers itself; `-furniture` is there for the documents other extractors may return as children. Its stored part holds scripts (and the code of event handler attributes and of `javascript:` addresses of resources and forms), styles, structured data (JSON-LD, microdata and RDFa values not shown), `<input type=hidden>` values and EPUB images no chapter shows; markup comments are stored data too, kept where they stand. `-stored=markup_comment` shows the comments alone (Outlook's conditional comments, for example), `-stored=macro` the scripts and that code, `-stored=stylesheet` the styles.
