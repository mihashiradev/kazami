# The help of Kazami

The articles of the **Help** section (`/help`) are plain Markdown files. You can edit them in any editor
or right on GitHub, without touching the code.

```
src/docs/
  ru/                 ← the original, translations are checked against it
    01-start.md
    02-overview.md
    …
  en/                 ← the other languages are translated from it
  uk/ de/ fr/ …       ← the same file names
  <language>/index.js ← puts the articles of the language into one file
public/docs/img/
  en/overview.jpg     ← screenshots; a language without its own folder shows the English ones
  ru/overview.jpg
  uk/overview.jpg
```

## What a file looks like

```markdown
---
title: Hosts and containers
description: One line under the heading and on the card in the contents.
---

The text of the article…

## A section

![Caption of the screenshot](hosts.jpg)
```

- **The file name** is `<number>-<address>.md`. The number sets the order in the contents, the address makes the link `/help/<address>`.
  In translations the file name must be **exactly the same** as in `ru/`.
- **The header** between `---` has `title` and `description`. Translate only the values, keep the keys.
- **Headings** `##` and `###` get into the block "On this page".

## What you can write

| What you need | How to write it |
| --- | --- |
| Bold: names of buttons and sections | `**Add host**` |
| Code, commands, names of metrics | `` `docker ps` `` or a block ```` ``` ```` |
| Keys | `<kbd>Ctrl</kbd> <kbd>K</kbd>` |
| A link to another article | `[Alerts](alerts)` or `[a section](hosts#adding-a-host)` |
| A link to a page of the application | `[Sources](/settings/sources)` |
| A screenshot | `![Caption](file-name.jpg)`, a file from `public/docs/img/<language>/` |
| A tip (blue callout) | `> **Tip.** Text…` |
| A warning (orange) | `> **Important.** Text…` (the word in each language is `important` in `src/i18n/locales/<language>/docs.js`) |
| A table | a plain Markdown table `\| … \| … \|` |

## How to translate an article

1. Copy the file from `en/` to the folder of the language under the same name.
2. Translate the text, `title` and `description`. Do not change names of pictures, addresses of links and code.
   A link to a section (`hosts#adding-a-host`) leads to a heading of the translation: use the words of that heading.
3. Write the names of buttons and sections as the interface has them in this language.
4. Run the check:

   ```
   npm run docs:check
   ```

   It tells when the translation has another number of sections, tables or callouts, when a picture is lost,
   or when a link leads to an article or a section that does not exist. One language: `node tools/docs-check.mjs --lang=de`.

Every article must be in all languages: without one of them the check fails. If a language has no screenshot,
the English one is shown.

## A new article

Create a file in `ru/` with the next number, for example `12-traces.md`, and it appears in the contents at once.
You can choose its icon in the contents in `src/views/HelpView.vue` (the `ICONS` dictionary, by the address of the article).

## Screenshots

The window is about 1200 px wide, the interface is in the language of the folder. The format is JPG or PNG, the name is the one in the article.
Labels of the page (search, "On this page", "Next") are translated in `src/i18n/locales/<language>/docs.js`.
