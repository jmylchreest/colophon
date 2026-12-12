# Colophon brand kit

Use [the D1 notebook](logo/notebook.svg) on adaptive backgrounds and [the favicon](logo/favicon.svg) at browser sizes. The [light](logo/notebook-light.svg) and [dark](logo/notebook-dark.svg) exports are for fixed backgrounds. The [wordmark](logo/wordmark.svg) includes outlined lettering and needs no web font.

[The palette](palette.json) records the Little Internet theme colours and the manual’s paper colour. Bricolage Grotesque sets headings and the wordmark, Inter sets body text, Newsreader sets quotations and IBM Plex Mono sets code.

Run `tools/sync-brand --check ../colophon.blog` from the repository root to compare the manual, website and Pen copies of both adaptive icons. Omit the path to check just the manual. Omit `--check` to refresh copies after editing the originals here.

The website repository keeps the editable Pen document, originals and campaign artwork. The [First leaves example](../docs/assets/examples/) contains the web-sized media needed to follow the manual offline. The product artwork stays outside the bundled themes.
