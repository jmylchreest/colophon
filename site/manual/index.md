---
type: documentation
title: "Colophon manual"
description: "Build a Markdown publication, inspect its feeds and check what each release sends."
docs:
  order: 1
---

Start with `colophon --version` and select the matching release of this manual. The [runnable sample publication](https://github.com/jmylchreest/colophon/tree/481b6a433d57256f30440172e590922b742e469c/examples/colophon-manual) supplies the inputs for these walkthroughs. They use the same two Markdown posts and Press theme across all three releases. The posts are English and Spanish editions of a single build note.

## Build the example

[Build and search a site](build/) from its project directory. The guide shows the output files to open and a query that finds the English edition.

[Generate speech and images locally](build/local-media/) with Piper or a command that reads from standard input.

## Match an illustration to a theme

[Follow one enamel kettle through three palettes](/guides/image-generation/#one-enamel-kettle-three-palettes). Choose variants for one image or a whole site and look up the tuning and edge settings.

## Prepare a publication

[Check syndication targets](publishing/syndication/) before sending translated posts to another service. The dry run shows which post would go to which destination. Its results depend on your Colophon version.

## Inspect the output

[Read the JSON Feed](reference/feed/) from the site serving this manual. The operation works against the site's published file. You can also [check fenced code in Press](build/code/) against the output from your release.


## Maintain the documentation site

[Publish release and development manuals from Git](hosting/git-releases/). This guide uses the newer publishing engine that hosts all three historical editions.
