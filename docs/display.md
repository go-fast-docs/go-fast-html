# What the file declares

Everything is extracted; nothing is dropped. Where the page itself declares that text is not displayed, or is drawn with no ink, the block (or the span, or the table cells) carries that reason in `Display`, following the page's own inheritance as CSS does. Only the element's attributes and its `style` attribute are read: **stylesheets (`<style>` and linked ones) and scripts are not evaluated**.

`hidden` is reported for:

- the `hidden` attribute, including `hidden="until-found"` (unless inline style gives another `display`);
- inline `display: none`;
- inline `visibility: hidden` or `collapse`, inherited, and undone by `visibility: visible` inside;
- the SVG presentation attribute `display="none"`;
- the SVG presentation attribute `visibility="hidden"` (or `collapse`), undone by `visible` inside;
- the content of `template`, which is inert by the element's definition.

`no_ink` is reported for:

- inline `opacity: 0` exactly;
- inline `color: transparent`, or a colour whose alpha is exactly 0 (undone by another colour inside).

The same rules apply to raw HTML in Markdown and to every EPUB chapter.

**Where a passage is hidden,** its span covers the white space the page loses with it, so that taking the span out of the text gives the text a browser shows: in `a <span hidden>x</span> b` the span is "x ", as the two spaces around "x" are one once it is not shown (core's rule, v0.1.26). Where a hidden line break took the place of a space that is shown, or a shown space joined a line feed or tab inside the hidden passage, the text keeps its own white space there.

**The boundary.** Colour, size, position and overlap are not judged. Nothing compares two values or applies a threshold: a text colour equal to its background, a font size of 0 or 1 pixel, a large negative offset, clipping, `opacity: 0.01` or a colour with alpha 0.01 give no reason. A rule in a stylesheet that hides a class gives no reason either, since stylesheets are not evaluated. A block with no `Display` value says nothing about whether a reader can see it.

**Not reported, no reason:** `noscript` (shown under a condition), closed `details` and `dialog` (shown on interaction), `rp`, and `aria-hidden` (which concerns assistive technology; it neither adds a reason nor removes one).

**Kept where they are, with no reason:** comments and attribute text are `note` blocks; a comment is stored data (`Attrs["stored"]` `markup_comment`), as are script and style text and `<input type=hidden>` values in the `stored` part, all left out by the renderers unless `RenderOptions.Stored` is set or `RenderOptions.StoredKinds` names their kind. A comment or attribute inside a hidden element still has no reason.

**Characters are kept.** Zero-width characters, Unicode tag characters, bidirectional controls and variation selectors stay in the text as written, with no reason and no warning.

**Attribute text.** Text a page keeps in attributes without drawing it in the flow of the page is extracted: `aria-label`, `aria-description`, `aria-roledescription`, `aria-placeholder`, `title` and `placeholder` on any element, and `alt` on an image map's `area`. Each becomes a `note` block with `Attrs` `type: attribute` and `attribute: <name>`, at the element's place (before the block the element is in, when that block has no text yet), with `Loc` the byte range of the attribute's value. The note sets no `Display` reason of its own: it carries the reason the page declares for the element the attribute is on, the one a block of that element's content has, so that the `title` of an element the page declares hidden, or drawn with no ink, is not given as shown (go-fast-core's documentation, `note` types). A value that only repeats the element's own text, or an image's alt text, after white space is collapsed, is left out, since that text is extracted already. **An image's alt text with `ImagesNone`.** With `Options.Images` `ImagesNone` (command: `-images none`) an image has no block, and its alt text, text its author wrote, is kept (go-fast-core's documentation, `Options`): a `note` block with `Attrs` `type: attribute` and `attribute: alt`, where the `image` block stands with images on, with the text, the `Loc` and the `Display` reason that block has: the alt text of an image the page declares hidden, or drawn with no ink, is not given as shown, as for every attribute note. Its `Loc` is the image's place, the bytes of the image's element (in Markdown, of `![alt](../src)`), not the bytes of the attribute's value as for the other attribute notes: the note stands for the `image` block, and the alt text of an image Markdown writes is not a run of bytes of the source. This holds for every image read as an `image` block: an `img` (and an SVG `image` with an `alt`) in a page, an EPUB chapter, the page of an MHTML file, a notebook's HTML, and an image Markdown writes (`![alt](../src)`). An image with no `alt`, or with one that holds no text (`alt=""`), has no note, as its `image` block has no text. A link around the image is not given: it is `Image.Href`, a field of the block there is none of. The note stands for the image: a part that holds nothing but such notes is `part.image_only`, as it is with images on ([Warnings](warnings.md#warnings)). With images on nothing changes: the alt text is the `image` block's text, and there is no such note. **Image map areas.** The notes of an `area` with an `href` (its `alt`, and its `title` or `aria-label` when it has them) carry the address, as written, as a link span over their whole text, with `Options.Spans` as links are; go-fast-odf gives the notes of an image map's area (its `svg:title` and `svg:desc`) the same link. An area with an address and no such text has no note, so nothing carries its address, and the address is not given; a `javascript:` or `vbscript:` one is stored as code instead, as a link's with no text is. A `javascript:` address on an area is counted in `input.active_content`, as on a link. `aria-labelledby` and `aria-describedby` are not followed: the elements they name are read where they stand, with the reasons their own declarations give.
