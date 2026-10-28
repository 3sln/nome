The first Chrome run stopped at `forminput/case-29.html` (progress). The exact captured error was:

```
Error: Font/image load failed
    at file:///Users/raystubbs/Projects/@3sln/nome/kin/scripts/acceptance-chrome.mjs:47:65

Node.js v24.6.0
```

This is an excerpt of the tool transcript, not a reconstructed full subprocess log. The fixture declared a font but rendered no glyph using it. The shared harness requires declared faces to load. Adding the printed F sentinel fixes fixture admission; it does not change control expectations. Later complete observations are in chrome.json.
