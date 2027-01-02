# Changelog

## [0.21.7](https://github.com/kiwifs/kiwifs/compare/v0.21.6...v0.21.7) (2027-01-02)


### Features

* **links:** resolve cross-space wiki links with the reader's permissions ([#687](https://github.com/kiwifs/kiwifs/issues/687)) ([424753b](https://github.com/kiwifs/kiwifs/commit/424753b24a3a6a7063eb0445390020de2487e676))
* **ui:** follow space-qualified wiki links and backlinks ([#689](https://github.com/kiwifs/kiwifs/issues/689)) ([887b8f5](https://github.com/kiwifs/kiwifs/commit/887b8f5e3f7fb804232710b5e00541f6d1237fb2))


### Bug Fixes

* **dql:** return an empty rows array when nothing matches ([#694](https://github.com/kiwifs/kiwifs/issues/694)) ([8e38a79](https://github.com/kiwifs/kiwifs/commit/8e38a79ae4df04bd6f4b822a2f31b593505659d8))

## [0.21.6](https://github.com/kiwifs/kiwifs/compare/v0.21.5...v0.21.6) (2027-01-02)


### Bug Fixes

* **auth:** require admin scope for visibility, webhooks, schemas and spaces ([e99a5de](https://github.com/kiwifs/kiwifs/commit/e99a5de9e190bb108a839157c1aa0dcbac01c309))
* **docexport:** keep HTML and TeX out of PDF and PPTX exports ([e99a5de](https://github.com/kiwifs/kiwifs/commit/e99a5de9e190bb108a839157c1aa0dcbac01c309))
* **dql:** match startswith and endswith text literally ([#686](https://github.com/kiwifs/kiwifs/issues/686)) ([a6537ed](https://github.com/kiwifs/kiwifs/commit/a6537eda6ecbb43428c3df7e056b804d29151c82))
* **webhooks:** refuse private-network targets unless allow_private is set ([e99a5de](https://github.com/kiwifs/kiwifs/commit/e99a5de9e190bb108a839157c1aa0dcbac01c309))

## [0.21.5](https://github.com/kiwifs/kiwifs/compare/v0.21.4...v0.21.5) (2026-12-27)


### Bug Fixes

* **mcp:** require the proxy's API key from callers of mcp --remote --http ([#685](https://github.com/kiwifs/kiwifs/issues/685)) ([1835ea4](https://github.com/kiwifs/kiwifs/commit/1835ea4574c2d51a7d1cd29a45d1d300e28f8ace))
* **pipeline:** reject If-Match writes to files that no longer exist ([#682](https://github.com/kiwifs/kiwifs/issues/682)) ([1b6ae6b](https://github.com/kiwifs/kiwifs/commit/1b6ae6b471be5ec954f26313e4b9616e7d1dfa4d))

## [0.21.4](https://github.com/kiwifs/kiwifs/compare/v0.21.3...v0.21.4) (2026-12-27)


### Features

* **links:** parse cross-space wiki links without local fallback ([#680](https://github.com/kiwifs/kiwifs/issues/680)) ([b77f1ba](https://github.com/kiwifs/kiwifs/commit/b77f1baa9d62fa53790033d1ffb70372530bd731))


### Bug Fixes

* **similar:** keep huge profile weights from collapsing Gower distance to 0 ([#681](https://github.com/kiwifs/kiwifs/issues/681)) ([c53f294](https://github.com/kiwifs/kiwifs/commit/c53f29444bbe46b159acdc6a4811b49525951376))
* **similar:** quote match JSON paths, match PathPrefix literally, extract nested inline vectors, and guard Gower edge cases ([#647](https://github.com/kiwifs/kiwifs/issues/647)) ([31d4734](https://github.com/kiwifs/kiwifs/commit/31d47349711f6029b3bae7ef4c7900c6b2f093c2))
* **ui:** split view follow-ups (per-pane widget state, save on close, stale pane sync, ToC hash) ([#631](https://github.com/kiwifs/kiwifs/issues/631)) ([14a6cc1](https://github.com/kiwifs/kiwifs/commit/14a6cc1183e9089fc6f425e6644b63f91ff233d7))
* **workspace:** use slash paths for embedded template discovery on Windows ([#673](https://github.com/kiwifs/kiwifs/issues/673)) ([3cc3d07](https://github.com/kiwifs/kiwifs/commit/3cc3d0715d5e3e43e439de62fa98c8c94b36c9dc))

## [0.21.3](https://github.com/kiwifs/kiwifs/compare/v0.21.2...v0.21.3) (2026-12-25)


### Bug Fixes

* **auth:** lock perspace spaces that have no applicable keys and keep auth flags across SIGHUP reloads ([b498b2f](https://github.com/kiwifs/kiwifs/commit/b498b2f5913d0641bb2752f68a658a65ef9b7144))
* **docexport:** never load a Marp config file from the knowledge base ([b498b2f](https://github.com/kiwifs/kiwifs/commit/b498b2f5913d0641bb2752f68a658a65ef9b7144))
* **importer:** stop MySQL import from honouring allowAllFiles in caller DSNs ([b498b2f](https://github.com/kiwifs/kiwifs/commit/b498b2f5913d0641bb2752f68a658a65ef9b7144))
* **mcp:** confine import paths to the root when serving MCP over HTTP ([b498b2f](https://github.com/kiwifs/kiwifs/commit/b498b2f5913d0641bb2752f68a658a65ef9b7144))
* **query:** compile aggregate where filters instead of splicing raw SQL ([b498b2f](https://github.com/kiwifs/kiwifs/commit/b498b2f5913d0641bb2752f68a658a65ef9b7144))
* **s3:** authorize the X-Amz-Copy-Source bucket, not just the destination ([b498b2f](https://github.com/kiwifs/kiwifs/commit/b498b2f5913d0641bb2752f68a658a65ef9b7144))

## [0.21.2](https://github.com/kiwifs/kiwifs/compare/v0.21.1...v0.21.2) (2026-12-22)


### Bug Fixes

* **api:** return 404 instead of 500 when reading a directory as a file ([#663](https://github.com/kiwifs/kiwifs/issues/663)) ([6ec2a13](https://github.com/kiwifs/kiwifs/commit/6ec2a139043b2c37b08bffeb56f372cedc474a31))
* **dql:** preserve table columns across pipes and line breaks ([#671](https://github.com/kiwifs/kiwifs/issues/671)) ([e67e9c2](https://github.com/kiwifs/kiwifs/commit/e67e9c2e25c871d44ac4d474e607cc2aa886639f))
* **dql:** treat folder prefixes as literal paths ([#667](https://github.com/kiwifs/kiwifs/issues/667)) ([da1f76f](https://github.com/kiwifs/kiwifs/commit/da1f76fe81dc426d885e6fdc1d8d1a5f5bc7e280))
* **embed:** split large documents into provider-sized embedding requests ([#658](https://github.com/kiwifs/kiwifs/issues/658)) ([e6bc01e](https://github.com/kiwifs/kiwifs/commit/e6bc01ec23fc6809a8189f1ec82273a463750033))
* **exporter:** preserve nested YAML fields in CSV exports ([#665](https://github.com/kiwifs/kiwifs/issues/665)) ([dfa99c2](https://github.com/kiwifs/kiwifs/commit/dfa99c26cca90fbfe6fb60da740ed36a1b0b01fd))
* **lint:** name the frontmatter key in YAML errors and document the write lint gate ([#661](https://github.com/kiwifs/kiwifs/issues/661)) ([fdf8949](https://github.com/kiwifs/kiwifs/commit/fdf89494a9875284a0dadef9f11b27c67cb76633))
* **lint:** report the real file line for frontmatter YAML errors ([#659](https://github.com/kiwifs/kiwifs/issues/659)) ([7bba55f](https://github.com/kiwifs/kiwifs/commit/7bba55f20452547ece93bd6c06f7e956f614f375))
* **markdown:** prefer exact headings in hierarchical lookups ([#669](https://github.com/kiwifs/kiwifs/issues/669)) ([0205513](https://github.com/kiwifs/kiwifs/commit/0205513184678be892f6133bbc8e39f85908ef93))
* **search:** match path prefixes literally in scoped queries ([#672](https://github.com/kiwifs/kiwifs/issues/672)) ([e1dd4b4](https://github.com/kiwifs/kiwifs/commit/e1dd4b491af1a71d79aa5b7eec372be92305762b))
* **ui:** preserve the active space in Markdown link URLs ([#666](https://github.com/kiwifs/kiwifs/issues/666)) ([013b924](https://github.com/kiwifs/kiwifs/commit/013b924e2acacd38d51f082a6842b6813add301a))


### Performance Improvements

* **markdown:** assemble section content once per heading ([#670](https://github.com/kiwifs/kiwifs/issues/670)) ([ab0bdde](https://github.com/kiwifs/kiwifs/commit/ab0bdde3f15116305610988bd9291a9be2590993))

## [0.21.1](https://github.com/kiwifs/kiwifs/compare/v0.21.0...v0.21.1) (2026-12-18)


### Bug Fixes

* **api:** add ETag, If-None-Match and Cache-Control to GET /tree ([#649](https://github.com/kiwifs/kiwifs/issues/649)) ([3f37541](https://github.com/kiwifs/kiwifs/commit/3f37541654347ca2e016d94c2ec6c53dbaad79b2))
* **api:** keep actors that contain | in changes, timeline, recent pages and velocity ([#633](https://github.com/kiwifs/kiwifs/issues/633)) ([51df680](https://github.com/kiwifs/kiwifs/commit/51df68014112f828a344ef8ce40f325f86ffc545))
* **claims:** preserve active claims across swap, chain, and self renames ([#643](https://github.com/kiwifs/kiwifs/issues/643)) ([940d3bb](https://github.com/kiwifs/kiwifs/commit/940d3bb77a25ed4588a92624626a16473aa78369))
* **dataview:** resolve contains/length and rollup across records, flatten, and expressions ([#642](https://github.com/kiwifs/kiwifs/issues/642)) ([de5bcfd](https://github.com/kiwifs/kiwifs/commit/de5bcfdd913c16fbe073622ccb9799995375e432))
* **draft:** prevent merge data loss, prune orphaned branches, and escape remote draft URLs ([#646](https://github.com/kiwifs/kiwifs/issues/646)) ([78cf1d1](https://github.com/kiwifs/kiwifs/commit/78cf1d12a20bb20ceac991648aa2517793d3a257))
* **exporter:** collect full CSV columns, enforce PathPrefix boundaries, propagate write errors, and stop early at Limit ([#635](https://github.com/kiwifs/kiwifs/issues/635)) ([18bc13f](https://github.com/kiwifs/kiwifs/commit/18bc13fd98ae3385d03cf8bb2b403b4b8160a117))
* **importer:** copy attachments in obsidian and markdown imports ([#632](https://github.com/kiwifs/kiwifs/issues/632)) ([39cecfd](https://github.com/kiwifs/kiwifs/commit/39cecfd9316c6b8defa50a0bdc6c24f84d9d0e76))
* **importer:** handle empty, multi-document, and deterministic wrapper YAML imports ([#640](https://github.com/kiwifs/kiwifs/issues/640)) ([4c5d829](https://github.com/kiwifs/kiwifs/commit/4c5d8299b2420a807e801f86cc21da3f6c9c092f))
* **importer:** skip symlinks and hidden entries when walking import folders ([#637](https://github.com/kiwifs/kiwifs/issues/637)) ([5615b50](https://github.com/kiwifs/kiwifs/commit/5615b5089eef6930a035e543bb234b21e7fe0be5))
* **jsoncanvas:** reject null arrays and update payloads ([#634](https://github.com/kiwifs/kiwifs/issues/634)) ([466f2ba](https://github.com/kiwifs/kiwifs/commit/466f2baf9467db4123f5909a94a81c8810100928))
* keep heading anchors in fix-broken and broken-link detection ([#639](https://github.com/kiwifs/kiwifs/issues/639)) ([0b83096](https://github.com/kiwifs/kiwifs/commit/0b83096b58e37af159a62149a8a33826cdde62ff))
* **memory:** normalize paths, episode prefixes, and numeric YAML IDs in Scan and InjectMergedFrom ([#644](https://github.com/kiwifs/kiwifs/issues/644)) ([6d1c0de](https://github.com/kiwifs/kiwifs/commit/6d1c0dec4acba6b7f4f988fdbdd8832dc8df9afb))
* **pipeline:** skip byte-identical writes instead of re-committing and re-broadcasting them ([#648](https://github.com/kiwifs/kiwifs/issues/648)) ([3f37541](https://github.com/kiwifs/kiwifs/commit/3f37541654347ca2e016d94c2ec6c53dbaad79b2))
* **refactor:** fix whitespace code masking, split typed-link fragments/conflicts, and empty-dir pruning ([#645](https://github.com/kiwifs/kiwifs/issues/645)) ([87eab22](https://github.com/kiwifs/kiwifs/commit/87eab224246673118775d0ddda5550389a91b744))
* **versioning:** commit leading-slash paths and stop one failed path from sinking the async git batch ([#650](https://github.com/kiwifs/kiwifs/issues/650)) ([3f37541](https://github.com/kiwifs/kiwifs/commit/3f37541654347ca2e016d94c2ec6c53dbaad79b2))
* **views:** fix formula composition, error propagation, and empty list slice ([#638](https://github.com/kiwifs/kiwifs/issues/638)) ([5dce99f](https://github.com/kiwifs/kiwifs/commit/5dce99f4d8179ff7b4fd54e8f3ac039f72451f43))


### Performance Improvements

* **api:** cache the file tree between writes ([#655](https://github.com/kiwifs/kiwifs/issues/655)) ([dbf425f](https://github.com/kiwifs/kiwifs/commit/dbf425f1ad9579aaa700a4bbe24a0cdfcc1ed6fb))

## [0.21.0](https://github.com/kiwifs/kiwifs/compare/v0.19.99...v0.21.0) (2026-12-08)


### Features

* **ui:** mount theme editor and persist preset selection ([#622](https://github.com/kiwifs/kiwifs/issues/622)) ([7c411dd](https://github.com/kiwifs/kiwifs/commit/7c411dd18017e39bfc024994167a9a136e676ce1))
* **ui:** split / side-by-side page view ([#426](https://github.com/kiwifs/kiwifs/issues/426)) ([#626](https://github.com/kiwifs/kiwifs/issues/626)) ([9ea5413](https://github.com/kiwifs/kiwifs/commit/9ea5413b4c48a0dfcdd9ecf6be997d80e315bc66))
* **vectorstore:** count embedding calls and tokens on /metrics ([#625](https://github.com/kiwifs/kiwifs/issues/625)) ([785b68e](https://github.com/kiwifs/kiwifs/commit/785b68e976313010657f1f1a38fd5d996d3eae18))
* **vectorstore:** report embedding token usage for non-OpenAI providers ([#630](https://github.com/kiwifs/kiwifs/issues/630)) ([e884206](https://github.com/kiwifs/kiwifs/commit/e884206f486034f4e9e9cfdc2d917f1881047c22)), closes [#628](https://github.com/kiwifs/kiwifs/issues/628)


### Bug Fixes

* **api:** count renamed pages under their new path in velocity ([#618](https://github.com/kiwifs/kiwifs/issues/618)) ([34a7846](https://github.com/kiwifs/kiwifs/commit/34a784656cc7fff57fa287f1d8aa3d9f5285ca02))
* confine symlinks, streamed writes and version history to the knowledge base ([e386d88](https://github.com/kiwifs/kiwifs/commit/e386d88da09abf8dadf46cb899b386f8b3537a19))
* keep API and served MCP import paths inside the knowledge base ([833a4be](https://github.com/kiwifs/kiwifs/commit/833a4be28f0ecd51b1b9631b865ec8cf5f005053))
* keep document export from reading files outside the knowledge base ([5f71e1d](https://github.com/kiwifs/kiwifs/commit/5f71e1d0f5972491ead139bb6725d2ea1ea4aa58))
* keep the web clipper and Croissant URL import off internal addresses ([1bd1888](https://github.com/kiwifs/kiwifs/commit/1bd1888d89f783ea81dfe6a4e4cb915465b07340))
* **links:** align RewriteLinks code-region skipping with CommonMark rules ([#621](https://github.com/kiwifs/kiwifs/issues/621)) ([dee918c](https://github.com/kiwifs/kiwifs/commit/dee918cdfa114fb02c62d3f669b47c2f6db489c1))
* only run official Airbyte connector images from the API ([9a766f6](https://github.com/kiwifs/kiwifs/commit/9a766f6c43f305c4d8da089ba87a68b1c44fa130))
* open SQLite imports read-only and accept only a single SELECT ([919b44f](https://github.com/kiwifs/kiwifs/commit/919b44f5b1a067a4d4eec3d806b35f55c7051b84))
* redact passwords in saved import connections returned by the API ([fdb5878](https://github.com/kiwifs/kiwifs/commit/fdb5878fb3ff507e6778a6de85ccbe940229edbe))
* render search snippets and playground SVGs without injecting HTML, and validate theme tokens ([305b74b](https://github.com/kiwifs/kiwifs/commit/305b74b1dd9bb02cf7627cfa24eff889a7f6e647))
* **ui:** close the theme editor on navigation and drop unsaved edits on close ([#627](https://github.com/kiwifs/kiwifs/issues/627)) ([b90e3d8](https://github.com/kiwifs/kiwifs/commit/b90e3d8ad2d97a096de23e9660d96f48959632c8))
* validate view names in MCP view tools ([34e9fcc](https://github.com/kiwifs/kiwifs/commit/34e9fcc6272896707fafac44fa6242c73c7f9bf8))

## [0.19.99](https://github.com/kiwifs/kiwifs/compare/v0.19.98...v0.19.99) (2026-11-30)


### Features

* **ui:** add workspace theme presets config ([#613](https://github.com/kiwifs/kiwifs/issues/613)) ([5e16dbd](https://github.com/kiwifs/kiwifs/commit/5e16dbdb5829f9cb500bdb033e2f19324da8261b))


### Bug Fixes

* keep server paths out of theme preset errors and document [ui.theme] ([#615](https://github.com/kiwifs/kiwifs/issues/615)) ([931886a](https://github.com/kiwifs/kiwifs/commit/931886af2fa083c81be2793437b261ec38873a21))

## [0.19.98](https://github.com/kiwifs/kiwifs/compare/v0.19.97...v0.19.98) (2026-11-28)


### Bug Fixes

* commit workflow, view and schema saves so backups include them ([#611](https://github.com/kiwifs/kiwifs/issues/611)) ([aed0ac1](https://github.com/kiwifs/kiwifs/commit/aed0ac1db03d986ef1033b3f9b6f76fa454b530c))

## [0.19.97](https://github.com/kiwifs/kiwifs/compare/v0.19.96...v0.19.97) (2026-11-26)


### Bug Fixes

* require auth on /mcp and /api/spaces and confine scoped keys ([1f7a2c3](https://github.com/kiwifs/kiwifs/commit/1f7a2c357263e0986ac6065ea48b8174ee478112))

## [0.19.96](https://github.com/kiwifs/kiwifs/compare/v0.19.95...v0.19.96) (2026-11-25)


### Bug Fixes

* **api:** show pages with non-ASCII names in recent pages, timeline and velocity ([#605](https://github.com/kiwifs/kiwifs/issues/605)) ([d13d199](https://github.com/kiwifs/kiwifs/commit/d13d199ca82de6e1bf6b745f94516a453413a558))
* **importer:** keep integer ids exact in JSON and JSONL imports ([#604](https://github.com/kiwifs/kiwifs/issues/604)) ([188ecfb](https://github.com/kiwifs/kiwifs/commit/188ecfb31ec08609d7a8a5edb85f447572dc2185))
* type JSON schema inference like the import; title-case non-ASCII column headers ([#607](https://github.com/kiwifs/kiwifs/issues/607)) ([b805fd6](https://github.com/kiwifs/kiwifs/commit/b805fd64698e7455161d289b39b9984306985239))

## [0.19.95](https://github.com/kiwifs/kiwifs/compare/v0.19.94...v0.19.95) (2026-11-20)


### Features

* **ui:** calendar view for frontmatter dates ([#427](https://github.com/kiwifs/kiwifs/issues/427)) ([#600](https://github.com/kiwifs/kiwifs/issues/600)) ([c631acb](https://github.com/kiwifs/kiwifs/commit/c631acb7b4001179f884f2323162bec13b4d4b77))


### Bug Fixes

* **importer:** drop the UTF-8 byte order mark from CSV files ([#599](https://github.com/kiwifs/kiwifs/issues/599)) ([f9a0ef5](https://github.com/kiwifs/kiwifs/commit/f9a0ef5ea9fa3d41ee43b3cf64ff4e5ac858796e))
* **importer:** keep identifiers as text in type inference; stop sampler hang ([#603](https://github.com/kiwifs/kiwifs/issues/603)) ([9e21fbc](https://github.com/kiwifs/kiwifs/commit/9e21fbca5903b1e6fdaf72adeb2c238fbc5470ba))
* **importer:** keep leading-zero values and long integer IDs as text ([#598](https://github.com/kiwifs/kiwifs/issues/598)) ([54dc6b9](https://github.com/kiwifs/kiwifs/commit/54dc6b98ccbb05ce92491ef7696e9e811e51cbac))

## [0.19.94](https://github.com/kiwifs/kiwifs/compare/v0.19.93...v0.19.94) (2026-11-15)


### Features

* **ui:** paste and drop images in the live and source editors ([#425](https://github.com/kiwifs/kiwifs/issues/425)) ([#595](https://github.com/kiwifs/kiwifs/issues/595)) ([79058b9](https://github.com/kiwifs/kiwifs/commit/79058b97f8c09f2d508aa3bec575f3e20c4be512))


### Bug Fixes

* **ui:** accept image drops in the live and source editors ([#597](https://github.com/kiwifs/kiwifs/issues/597)) ([a97a9c3](https://github.com/kiwifs/kiwifs/commit/a97a9c326821423e1884cd82e0c2d1427c18c345))

## [0.19.93](https://github.com/kiwifs/kiwifs/compare/v0.19.92...v0.19.93) (2026-11-15)


### Features

* **api:** trash deleted files and restore them ([#420](https://github.com/kiwifs/kiwifs/issues/420)) ([#589](https://github.com/kiwifs/kiwifs/issues/589)) ([a46a0bf](https://github.com/kiwifs/kiwifs/commit/a46a0bffb44436924a609f7eb61a1c19fa097c8d))


### Bug Fixes

* **api:** scope trash routes to the API key's space and prefix ([#594](https://github.com/kiwifs/kiwifs/issues/594)) ([cee9025](https://github.com/kiwifs/kiwifs/commit/cee9025bf0bc93fd17af9d29dfd64e9e4ca559c9))

## [0.19.92](https://github.com/kiwifs/kiwifs/compare/v0.19.91...v0.19.92) (2026-11-13)


### Features

* **search:** kiwi_recall fusion retrieval over keyword, vector and graph ([#590](https://github.com/kiwifs/kiwifs/issues/590)) ([771c855](https://github.com/kiwifs/kiwifs/commit/771c85581e070e41adcaad85b17c372008b40f8e)), closes [#422](https://github.com/kiwifs/kiwifs/issues/422)


### Bug Fixes

* **api:** let read-scoped keys call read-only POST endpoints ([#592](https://github.com/kiwifs/kiwifs/issues/592)) ([44e4be5](https://github.com/kiwifs/kiwifs/commit/44e4be56b50f0ad08dfc1586919845bb40ccf52b))

## [0.19.91](https://github.com/kiwifs/kiwifs/compare/v0.19.90...v0.19.91) (2026-11-12)


### Features

* **janitor:** detect external link rot ([#586](https://github.com/kiwifs/kiwifs/issues/586)) ([4c57e46](https://github.com/kiwifs/kiwifs/commit/4c57e466f9c9a280387db3abaf169a0bd9e589db)), closes [#423](https://github.com/kiwifs/kiwifs/issues/423)


### Bug Fixes

* **janitor:** keep the link checker off internal addresses ([#588](https://github.com/kiwifs/kiwifs/issues/588)) ([df4f896](https://github.com/kiwifs/kiwifs/commit/df4f896c6fc0a50703b7d94baaa827cd69b516f7))

## [0.19.90](https://github.com/kiwifs/kiwifs/compare/v0.19.89...v0.19.90) (2026-11-11)


### Bug Fixes

* **ui:** recover from stale build chunks and show wide-diagram scroll cue ([#584](https://github.com/kiwifs/kiwifs/issues/584)) ([65ee8f0](https://github.com/kiwifs/kiwifs/commit/65ee8f00f1778233fd3a5067f6f6aa7c88af1f55))

## [0.19.89](https://github.com/kiwifs/kiwifs/compare/v0.19.88...v0.19.89) (2026-11-10)


### Bug Fixes

* **ui:** keep widget labels inside the canvas; prices are not math ([#582](https://github.com/kiwifs/kiwifs/issues/582)) ([3b93200](https://github.com/kiwifs/kiwifs/commit/3b932003b971fdc6f6a03b79e1a43c827cf66334))

## [0.19.88](https://github.com/kiwifs/kiwifs/compare/v0.19.87...v0.19.88) (2026-11-10)


### Bug Fixes

* **ci:** auto-merge Cursor agent fix ([#579](https://github.com/kiwifs/kiwifs/issues/579)) ([6cd2c8d](https://github.com/kiwifs/kiwifs/commit/6cd2c8d86823888758da2bc09039cab92ccaa6db))
* **ui:** widget crashes and clipping found by linting a large workspace ([#580](https://github.com/kiwifs/kiwifs/issues/580)) ([4d7fdba](https://github.com/kiwifs/kiwifs/commit/4d7fdbad8b1c96fe4ef20bb5140b2190816ab4dd))

## [0.19.87](https://github.com/kiwifs/kiwifs/compare/v0.19.86...v0.19.87) (2026-11-10)


### Features

* **ui:** Mermaid 12 with a real diagram palette ([#577](https://github.com/kiwifs/kiwifs/issues/577)) ([1a59ca3](https://github.com/kiwifs/kiwifs/commit/1a59ca386a45e6dd6bd874a13dbfe8f0c06198fa))

## [0.19.86](https://github.com/kiwifs/kiwifs/compare/v0.19.85...v0.19.86) (2026-11-10)


### Bug Fixes

* **ui:** fit widget labels to their shapes and keep diagrams readable ([#575](https://github.com/kiwifs/kiwifs/issues/575)) ([1b3924b](https://github.com/kiwifs/kiwifs/commit/1b3924b191756887e0aec899cfc59cf5005ad0b5))

## [0.19.85](https://github.com/kiwifs/kiwifs/compare/v0.19.84...v0.19.85) (2026-11-08)


### Bug Fixes

* **search:** match tag: queries against tags list ([#572](https://github.com/kiwifs/kiwifs/issues/572)) ([f64b3dc](https://github.com/kiwifs/kiwifs/commit/f64b3dc824fecfc398000dbda38c546c32e758e9))
* **ui:** keep times and other colons in prose from rendering as empty directives ([#574](https://github.com/kiwifs/kiwifs/issues/574)) ([72350b0](https://github.com/kiwifs/kiwifs/commit/72350b01dddf3fcb0b884008f92b82baf80a3ed1))

## [0.19.84](https://github.com/kiwifs/kiwifs/compare/v0.19.83...v0.19.84) (2026-11-01)


### Features

* per-space slash commands file and callout commands ([#569](https://github.com/kiwifs/kiwifs/issues/569)) ([36540a7](https://github.com/kiwifs/kiwifs/commit/36540a7afbbe5db946b52326fc41ed1ab44381a3)), closes [#566](https://github.com/kiwifs/kiwifs/issues/566)

## [0.19.83](https://github.com/kiwifs/kiwifs/compare/v0.19.82...v0.19.83) (2026-11-01)


### Bug Fixes

* **ui:** drop the typed query when accepting slash and wikilink completions ([#567](https://github.com/kiwifs/kiwifs/issues/567)) ([17a6bca](https://github.com/kiwifs/kiwifs/commit/17a6bcac82cb062ab823d7c94612636656c12bd3)), closes [#565](https://github.com/kiwifs/kiwifs/issues/565)

## [0.19.82](https://github.com/kiwifs/kiwifs/compare/v0.19.81...v0.19.82) (2026-10-31)


### Features

* **ui:** kiwi-app kit, runtime and live theme updates ([#558](https://github.com/kiwifs/kiwifs/issues/558)) ([33016b3](https://github.com/kiwifs/kiwifs/commit/33016b358447c1a7753a143ac6e3c61b4c807996))
* **ui:** live preview editor mode and lossless visual saves ([#564](https://github.com/kiwifs/kiwifs/issues/564)) ([56a9b62](https://github.com/kiwifs/kiwifs/commit/56a9b622ac74742fef81139e68ea54ba5a354e2f)), closes [#563](https://github.com/kiwifs/kiwifs/issues/563)


### Bug Fixes

* **api:** keep kiwi-app src= files linked and inert ([#560](https://github.com/kiwifs/kiwifs/issues/560)) ([c3fefb2](https://github.com/kiwifs/kiwifs/commit/c3fefb2c56da0a88357013761b936a09febe799a))

## [0.19.81](https://github.com/kiwifs/kiwifs/compare/v0.19.80...v0.19.81) (2026-10-28)


### Bug Fixes

* **auth:** enforce configured auth on S3 and WebDAV ([#557](https://github.com/kiwifs/kiwifs/issues/557)) ([dfcfb3d](https://github.com/kiwifs/kiwifs/commit/dfcfb3d5e18eaad1d3656c1dcadc0976a836828b))
* **ui:** preserve live editor state after autosave ([#552](https://github.com/kiwifs/kiwifs/issues/552)) ([8597fd4](https://github.com/kiwifs/kiwifs/commit/8597fd4dc898d8b220d482ce5d756c57c5286b2a))
* **ui:** preserve sidebar rename focus after menu close ([#553](https://github.com/kiwifs/kiwifs/issues/553)) ([4c3b765](https://github.com/kiwifs/kiwifs/commit/4c3b765291131c323d8f45219a6852014d2ce4bc))
* **ui:** stop double-encoding spaces in page link URLs ([#554](https://github.com/kiwifs/kiwifs/issues/554)) ([93e90da](https://github.com/kiwifs/kiwifs/commit/93e90da6a6d270a4cf84ab91d758d7683548c210))

## [0.19.80](https://github.com/kiwifs/kiwifs/compare/v0.19.79...v0.19.80) (2026-10-24)


### Features

* **spaces:** back up each space to its own remote ([#550](https://github.com/kiwifs/kiwifs/issues/550)) ([ebcd8ab](https://github.com/kiwifs/kiwifs/commit/ebcd8abfdbaf6ec2f186390db204e323e425e099))

## [0.19.79](https://github.com/kiwifs/kiwifs/compare/v0.19.78...v0.19.79) (2026-10-23)


### Features

* **ui:** open shortcut sheet with ? and make it searchable ([#546](https://github.com/kiwifs/kiwifs/issues/546)) ([c1d537a](https://github.com/kiwifs/kiwifs/commit/c1d537a355ff36391b22db3fcb8c8fe047b2795b))
* **ui:** preview wiki-link targets on hover ([#543](https://github.com/kiwifs/kiwifs/issues/543)) ([20d2413](https://github.com/kiwifs/kiwifs/commit/20d241342070f9ab1b4d10a7522ce588b04b2fff))


### Bug Fixes

* **ui:** leave ? to Excalidraw and let the shortcut sheet grow ([#548](https://github.com/kiwifs/kiwifs/issues/548)) ([d06c4bc](https://github.com/kiwifs/kiwifs/commit/d06c4bce0d183230ca5c664695f594aefc26271b))
* **ui:** tighten wiki-link preview follow-ups ([#545](https://github.com/kiwifs/kiwifs/issues/545)) ([4cb2443](https://github.com/kiwifs/kiwifs/commit/4cb2443243854b34ebf76674fb8932267bc7c88d))

## [0.19.78](https://github.com/kiwifs/kiwifs/compare/v0.19.77...v0.19.78) (2026-10-19)


### Bug Fixes

* **import:** support obsidian in the API and clean up preview bodies ([#541](https://github.com/kiwifs/kiwifs/issues/541)) ([389bb72](https://github.com/kiwifs/kiwifs/commit/389bb72ad0c43e66ba86b7fd65441f9d7903f005))

## [0.19.77](https://github.com/kiwifs/kiwifs/compare/v0.19.76...v0.19.77) (2026-10-19)


### Bug Fixes

* **import:** pass path and query through preview and infer-fields ([#539](https://github.com/kiwifs/kiwifs/issues/539)) ([24fddbf](https://github.com/kiwifs/kiwifs/commit/24fddbf476b185b8998574a99ee01a334edce01d))

## [0.19.76](https://github.com/kiwifs/kiwifs/compare/v0.19.75...v0.19.76) (2026-10-14)


### Features

* agent-driven restructuring — refactor over MCP, edits, selection, revert and review ([#537](https://github.com/kiwifs/kiwifs/issues/537)) ([8900833](https://github.com/kiwifs/kiwifs/commit/8900833a137a26a168601d69513c89d46f998c5a))

## [0.19.75](https://github.com/kiwifs/kiwifs/compare/v0.19.74...v0.19.75) (2026-10-13)


### Features

* **diagrams:** render D2 fences to SVG in-process ([#535](https://github.com/kiwifs/kiwifs/issues/535)) ([f05c3d7](https://github.com/kiwifs/kiwifs/commit/f05c3d75ee8fb2cabc5eecb8d04aee769d266e49))

## [0.19.74](https://github.com/kiwifs/kiwifs/compare/v0.19.73...v0.19.74) (2026-10-13)


### Features

* refactor plan/apply — move and merge pages without breaking links ([#533](https://github.com/kiwifs/kiwifs/issues/533)) ([e3b3318](https://github.com/kiwifs/kiwifs/commit/e3b3318c952613f06e4c4b022434889dd04367b0))

## [0.19.73](https://github.com/kiwifs/kiwifs/compare/v0.19.72...v0.19.73) (2026-10-12)


### Bug Fixes

* **widgets:** error on strict array, matrix, tree and memory fences with nothing to draw ([#531](https://github.com/kiwifs/kiwifs/issues/531)) ([e4b5bcf](https://github.com/kiwifs/kiwifs/commit/e4b5bcf6d256152790f6b3d61d780cc1e7260115))

## [0.19.72](https://github.com/kiwifs/kiwifs/compare/v0.19.71...v0.19.72) (2026-10-11)


### Features

* **widgets:** typed widget fences, shared playback clock, inspect bus, new canvases ([#527](https://github.com/kiwifs/kiwifs/issues/527)) ([af47375](https://github.com/kiwifs/kiwifs/commit/af473759ec8f13a96f1d055d32f0b9fedb376b04))

## [0.19.71](https://github.com/kiwifs/kiwifs/compare/v0.19.70...v0.19.71) (2026-10-11)


### Features

* **ui:** Storybook coverage for quizzes, live widgets, and diagram focus ([#528](https://github.com/kiwifs/kiwifs/issues/528)) ([98bbcee](https://github.com/kiwifs/kiwifs/commit/98bbceef947ae672b1a3525c647d36e45c715918))

## [0.19.70](https://github.com/kiwifs/kiwifs/compare/v0.19.69...v0.19.70) (2026-10-09)


### Features

* **widgets:** DP-ready ArrayView/MatrixView, ArrayStack, BitsView, scoped playback keys ([#524](https://github.com/kiwifs/kiwifs/issues/524)) ([9d7f2e5](https://github.com/kiwifs/kiwifs/commit/9d7f2e5d4446978f42fd0a9ca775910018939526))

## [0.19.69](https://github.com/kiwifs/kiwifs/compare/v0.19.68...v0.19.69) (2026-10-09)


### Features

* **ui:** diagram widgets — shaped/grouped GraphView, SequenceView, steppable Mermaid ([#522](https://github.com/kiwifs/kiwifs/issues/522)) ([3e47f2f](https://github.com/kiwifs/kiwifs/commit/3e47f2fc9ed402db9fada48eefc769c411553290))

## [0.19.68](https://github.com/kiwifs/kiwifs/compare/v0.19.67...v0.19.68) (2026-10-09)


### Features

* **widgets:** animated forests, parent pointers, group colors, ghost edges ([#520](https://github.com/kiwifs/kiwifs/issues/520)) ([bb4df56](https://github.com/kiwifs/kiwifs/commit/bb4df56e8f6397c9824cf307d325cb550268f49d))

## [0.19.67](https://github.com/kiwifs/kiwifs/compare/v0.19.66...v0.19.67) (2026-10-08)


### Bug Fixes

* **ui:** table layout, wiki-link classes, and wiki links in PDF export ([#518](https://github.com/kiwifs/kiwifs/issues/518)) ([0ecca1e](https://github.com/kiwifs/kiwifs/commit/0ecca1eea4a51e7eca261a334b7a37d4d06bc8b5))

## [0.19.66](https://github.com/kiwifs/kiwifs/compare/v0.19.65...v0.19.66) (2026-10-08)


### Bug Fixes

* **ui:** pin Typst wasm CDN URLs to installed package versions ([#516](https://github.com/kiwifs/kiwifs/issues/516)) ([c78c035](https://github.com/kiwifs/kiwifs/commit/c78c0352ab1e909221e4690a755ebda35cc48e2e))

## [0.19.65](https://github.com/kiwifs/kiwifs/compare/v0.19.64...v0.19.65) (2026-09-29)


### Bug Fixes

* **api:** require auth for /raw and llms.txt when auth is enabled ([#514](https://github.com/kiwifs/kiwifs/issues/514)) ([004d93c](https://github.com/kiwifs/kiwifs/commit/004d93cb6889a1868689ca5a871ac5e5fb402491))

## [0.19.64](https://github.com/kiwifs/kiwifs/compare/v0.19.63...v0.19.64) (2026-09-29)


### Features

* add Kiwi Quiz callouts that keep answer keys out of search ([#512](https://github.com/kiwifs/kiwifs/issues/512)) ([a5b913a](https://github.com/kiwifs/kiwifs/commit/a5b913afc0ba4087da75369e6a0420219c2e4867))

## [0.19.63](https://github.com/kiwifs/kiwifs/compare/v0.19.62...v0.19.63) (2026-09-25)


### Bug Fixes

* **ui:** start the progress tracker with sections collapsed ([#510](https://github.com/kiwifs/kiwifs/issues/510)) ([775e275](https://github.com/kiwifs/kiwifs/commit/775e2758166d49a767d4c6d4111531483a55f15a))

## [0.19.62](https://github.com/kiwifs/kiwifs/compare/v0.19.61...v0.19.62) (2026-08-20)


### Features

* **ui:** add Storybook coverage for new screens and blocks ([#508](https://github.com/kiwifs/kiwifs/issues/508)) ([fef44b1](https://github.com/kiwifs/kiwifs/commit/fef44b1e30d35aaa36823e32cb922bb290a9e226))

## [0.19.61](https://github.com/kiwifs/kiwifs/compare/v0.19.60...v0.19.61) (2026-08-18)


### Features

* **ui:** reading-order nav, content blocks, and unambiguous multi-space URLs ([#506](https://github.com/kiwifs/kiwifs/issues/506)) ([ffa3b31](https://github.com/kiwifs/kiwifs/commit/ffa3b314143778b512f598a4e2cd0f1913fd7d1d))

## [0.19.60](https://github.com/kiwifs/kiwifs/compare/v0.19.59...v0.19.60) (2026-08-18)


### Features

* name the primary space and resolve relative space roots ([#504](https://github.com/kiwifs/kiwifs/issues/504)) ([4d99c38](https://github.com/kiwifs/kiwifs/commit/4d99c38f05271c3cba8683fa0d8d673458650a04))

## [0.19.59](https://github.com/kiwifs/kiwifs/compare/v0.19.58...v0.19.59) (2026-08-18)


### Features

* **ui:** tracker modes and configurable banner tags ([#502](https://github.com/kiwifs/kiwifs/issues/502)) ([33b359b](https://github.com/kiwifs/kiwifs/commit/33b359bf9597fda339f985f0c5f2ad70143588f9))


### Bug Fixes

* **ci:** auto-merge Cursor agent fix ([#501](https://github.com/kiwifs/kiwifs/issues/501)) ([76d2a8a](https://github.com/kiwifs/kiwifs/commit/76d2a8a964125bcaa2b2838b4cc033fbb517f1f2))

## [0.19.58](https://github.com/kiwifs/kiwifs/compare/v0.19.57...v0.19.58) (2026-08-17)


### Features

* **ui:** render math in every widget label ([#499](https://github.com/kiwifs/kiwifs/issues/499)) ([9c29086](https://github.com/kiwifs/kiwifs/commit/9c29086f99aa2337593bd6c2330d091d26930aaf))

## [0.19.57](https://github.com/kiwifs/kiwifs/compare/v0.19.56...v0.19.57) (2026-08-17)


### Features

* **ui:** hide edit, history, and publish via [ui.features] ([#497](https://github.com/kiwifs/kiwifs/issues/497)) ([73cd948](https://github.com/kiwifs/kiwifs/commit/73cd948d02f08a34c697d453d6c4aadd870ef4d4))

## [0.19.56](https://github.com/kiwifs/kiwifs/compare/v0.19.55...v0.19.56) (2026-08-17)


### Features

* **ui:** size MatrixView row headers and render cell math ([#495](https://github.com/kiwifs/kiwifs/issues/495)) ([68f78ff](https://github.com/kiwifs/kiwifs/commit/68f78ff7b69316eda30068de1a1d77741a4a6292))

## [0.19.55](https://github.com/kiwifs/kiwifs/compare/v0.19.54...v0.19.55) (2026-08-17)


### Features

* **ui:** add PlotView for curves, area, and scatter ([#493](https://github.com/kiwifs/kiwifs/issues/493)) ([45e21d4](https://github.com/kiwifs/kiwifs/commit/45e21d4cfcb23ffa8f42f7abbddf07f18d25211d))

## [0.19.54](https://github.com/kiwifs/kiwifs/compare/v0.19.53...v0.19.54) (2026-08-17)


### Features

* **ui:** keep binary TreeView children on their left/right slots ([#491](https://github.com/kiwifs/kiwifs/issues/491)) ([06bfc63](https://github.com/kiwifs/kiwifs/commit/06bfc6331733ce0d6c9ed200eb0eb320fe9dd88e))

## [0.19.53](https://github.com/kiwifs/kiwifs/compare/v0.19.52...v0.19.53) (2026-08-12)


### Features

* retrieval evaluation, hybrid search, context packs, Croissant import, claim provenance ([#489](https://github.com/kiwifs/kiwifs/issues/489)) ([f269bd2](https://github.com/kiwifs/kiwifs/commit/f269bd2dde387461ad8105af0f5ee0eda50573fe))

## [0.19.52](https://github.com/kiwifs/kiwifs/compare/v0.19.51...v0.19.52) (2026-08-12)


### Features

* structured records, similarity search, contextual chunks, query-driven blocks ([#487](https://github.com/kiwifs/kiwifs/issues/487)) ([24197a3](https://github.com/kiwifs/kiwifs/commit/24197a3610532aac6655c00fab6ca88f77b38e41))

## [0.19.51](https://github.com/kiwifs/kiwifs/compare/v0.19.50...v0.19.51) (2026-08-12)


### Features

* **ui:** add a calendar date field to widget scope ([#484](https://github.com/kiwifs/kiwifs/issues/484)) ([8cff9a8](https://github.com/kiwifs/kiwifs/commit/8cff9a837d567780a23175af8c0c900371b47e8e))


### Bug Fixes

* **schema:** validate nested frontmatter, add configurable discriminator ([#486](https://github.com/kiwifs/kiwifs/issues/486)) ([a235033](https://github.com/kiwifs/kiwifs/commit/a235033a38d8fd53eb5eb981bac41a546b45c243))

## [0.19.50](https://github.com/kiwifs/kiwifs/compare/v0.19.49...v0.19.50) (2026-08-04)


### Features

* **ui:** filter the page tracker by frontmatter tags ([#478](https://github.com/kiwifs/kiwifs/issues/478)) ([785c9c3](https://github.com/kiwifs/kiwifs/commit/785c9c3314f7cbbe4854b979652cb0fe40842619))
* **ui:** give each tracker tag its own colour ([#481](https://github.com/kiwifs/kiwifs/issues/481)) ([2ac35cf](https://github.com/kiwifs/kiwifs/commit/2ac35cf7b8655b17dca57f8031682bd2e39ea1eb))
* **webdav:** add X-Actor header support ([#482](https://github.com/kiwifs/kiwifs/issues/482)) ([65af208](https://github.com/kiwifs/kiwifs/commit/65af2080867ee1f3fb4972ebaab86555614941c7))


### Bug Fixes

* **ci:** auto-merge Cursor agent fix ([#480](https://github.com/kiwifs/kiwifs/issues/480)) ([021001c](https://github.com/kiwifs/kiwifs/commit/021001c8d2476cefbda2855a1dfd03e3d733580e))
* **webdav:** normalize X-Actor and correct write-identity docs ([#483](https://github.com/kiwifs/kiwifs/issues/483)) ([c8e7775](https://github.com/kiwifs/kiwifs/commit/c8e7775dc641a1fa7adc14e35604009fd3f4a767))

## [0.19.49](https://github.com/kiwifs/kiwifs/compare/v0.19.48...v0.19.49) (2026-08-02)


### Features

* **ui:** widgets for recursion, intervals, stacks, and non-linear structures ([#476](https://github.com/kiwifs/kiwifs/issues/476)) ([5bfbd99](https://github.com/kiwifs/kiwifs/commit/5bfbd9905c8beb62f795b63f68fa2426d941e57b))

## [0.19.48](https://github.com/kiwifs/kiwifs/compare/v0.19.47...v0.19.48) (2026-08-02)


### Bug Fixes

* **ui:** make widgets legible on light surfaces ([#474](https://github.com/kiwifs/kiwifs/issues/474)) ([c4cd8b6](https://github.com/kiwifs/kiwifs/commit/c4cd8b6e5a99dc01d7cc6d1a0b0c475cb30af558))

## [0.19.47](https://github.com/kiwifs/kiwifs/compare/v0.19.46...v0.19.47) (2026-08-02)


### Bug Fixes

* **ui:** define widget theme tokens and repair alpha tints ([#472](https://github.com/kiwifs/kiwifs/issues/472)) ([c91937d](https://github.com/kiwifs/kiwifs/commit/c91937d4edb110b4d6b0ec0fff665b248f4c5088))

## [0.19.46](https://github.com/kiwifs/kiwifs/compare/v0.19.45...v0.19.46) (2026-08-02)


### Features

* **ui:** let live widgets write personal state and read the page index ([#470](https://github.com/kiwifs/kiwifs/issues/470)) ([11a3c2d](https://github.com/kiwifs/kiwifs/commit/11a3c2defc94656d47e0b60e1102336b86d047c2))

## [0.19.45](https://github.com/kiwifs/kiwifs/compare/v0.19.44...v0.19.45) (2026-07-29)


### Features

* **ui:** add ActivityGrid widget and read-only useLocalState hook ([#468](https://github.com/kiwifs/kiwifs/issues/468)) ([9400127](https://github.com/kiwifs/kiwifs/commit/9400127d95f81cca961c8a904b62730e547b1df1))

## [0.19.44](https://github.com/kiwifs/kiwifs/compare/v0.19.43...v0.19.44) (2026-07-16)


### Bug Fixes

* **ui:** make internal links open correctly in new tabs ([#466](https://github.com/kiwifs/kiwifs/issues/466)) ([0d879a2](https://github.com/kiwifs/kiwifs/commit/0d879a2fa2fb8a6cbda4c9474cb846c5c36f9bad))

## [0.19.43](https://github.com/kiwifs/kiwifs/compare/v0.19.42...v0.19.43) (2026-07-16)


### Features

* **api:** wiki-link refactoring — rename-dir with backlink updates, broken links & orphans APIs ([#455](https://github.com/kiwifs/kiwifs/issues/455)) ([4b42552](https://github.com/kiwifs/kiwifs/commit/4b4255279e828f524794c2c5f5e0828f788b773d))
* **links:** directory-aware wiki-link resolution across UI and backend ([#464](https://github.com/kiwifs/kiwifs/issues/464)) ([20867e8](https://github.com/kiwifs/kiwifs/commit/20867e8b594b3a20e69637ebfb01f7c3a48ac41e))
* **tree:** replace order metadata with natural sort ([#448](https://github.com/kiwifs/kiwifs/issues/448)) ([3b469fa](https://github.com/kiwifs/kiwifs/commit/3b469fae7259aa644cfca8c36e4d08dab3eb20bb))
* **ui:** add BarView widget for bar/chart visualizations ([#462](https://github.com/kiwifs/kiwifs/issues/462)) ([c72c9ac](https://github.com/kiwifs/kiwifs/commit/c72c9ac4130a991131a5ee2f0ac963cea3d4f31e))
* **ui:** add bookmark toggle to PageTracker ([#461](https://github.com/kiwifs/kiwifs/issues/461)) ([9330f34](https://github.com/kiwifs/kiwifs/commit/9330f344c999473bc541d695b9bbce219975b18e))
* **ui:** embeddable npm package @kiwifs/ui with headless components ([#460](https://github.com/kiwifs/kiwifs/issues/460)) ([a328732](https://github.com/kiwifs/kiwifs/commit/a328732767cd898c30d0eb2eea7dbbca5295cf38))
* **ui:** enhance widget components — AnnotationBar markdown, ArrayView sublabels, MatrixView triangular, GraphEdge labels ([#452](https://github.com/kiwifs/kiwifs/issues/452)) ([a8ac5da](https://github.com/kiwifs/kiwifs/commit/a8ac5da90e82b95d316400babe5c07b79824c59e))


### Bug Fixes

* **api:** improve fuzzy matcher for numbered directories and _index targets ([#457](https://github.com/kiwifs/kiwifs/issues/457)) ([e2be6fe](https://github.com/kiwifs/kiwifs/commit/e2be6fe2f93eb1e42ca2c7f7683c579b29a659f3))
* **ci:** auto-merge Cursor agent fix ([#453](https://github.com/kiwifs/kiwifs/issues/453)) ([2c3f5ab](https://github.com/kiwifs/kiwifs/commit/2c3f5ab5ee714de6ba7e13a2388e495b4186e819))
* **links:** skip escaped-pipe wiki-links in RewriteLinks ([#459](https://github.com/kiwifs/kiwifs/issues/459)) ([51d68eb](https://github.com/kiwifs/kiwifs/commit/51d68ebe3706209a071cb6e111151ba0e4d7f255))
* **tracker:** include problems in nested subfolders ([#449](https://github.com/kiwifs/kiwifs/issues/449)) ([abb8daa](https://github.com/kiwifs/kiwifs/commit/abb8daa52ab0ed65d0493f38bc24e4d8a2f04cda))
* **ui:** MatrixView centerRows supports "start" alignment for staircase grids ([#454](https://github.com/kiwifs/kiwifs/issues/454)) ([9bcbb03](https://github.com/kiwifs/kiwifs/commit/9bcbb03eb11209b193a6dfc18ffebd2b8aa7e5b2))
* **ui:** normalize relative paths in markdown anchor links ([#447](https://github.com/kiwifs/kiwifs/issues/447)) ([f344f2b](https://github.com/kiwifs/kiwifs/commit/f344f2bd0e750fec2b00f5287597dc9d1d781587))
* **ui:** paginate PageTracker meta so all pages load ([#465](https://github.com/kiwifs/kiwifs/issues/465)) ([932ab35](https://github.com/kiwifs/kiwifs/commit/932ab35c707545184bd6180879e3f0b82de2a57e))
* **ui:** support SPA navigation for standard markdown .md#anchor links ([#446](https://github.com/kiwifs/kiwifs/issues/446)) ([11cfed9](https://github.com/kiwifs/kiwifs/commit/11cfed9b1ca4ca68a5628a7683f28cf5eebc8084))
* **ui:** use correct /me/state route for local state persistence ([#450](https://github.com/kiwifs/kiwifs/issues/450)) ([40b0b30](https://github.com/kiwifs/kiwifs/commit/40b0b308cac9574aa3d479b731aaae9f078dafd6))

## [0.19.42](https://github.com/kiwifs/kiwifs/compare/v0.19.41...v0.19.42) (2026-07-13)


### Features

* **ui:** add BarView widget for bar/chart visualizations ([#462](https://github.com/kiwifs/kiwifs/issues/462)) ([c72c9ac](https://github.com/kiwifs/kiwifs/commit/c72c9ac4130a991131a5ee2f0ac963cea3d4f31e))
* **ui:** add bookmark toggle to PageTracker ([#461](https://github.com/kiwifs/kiwifs/issues/461)) ([9330f34](https://github.com/kiwifs/kiwifs/commit/9330f344c999473bc541d695b9bbce219975b18e))
* **ui:** embeddable npm package @kiwifs/ui with headless components ([#460](https://github.com/kiwifs/kiwifs/issues/460)) ([a328732](https://github.com/kiwifs/kiwifs/commit/a328732767cd898c30d0eb2eea7dbbca5295cf38))


### Bug Fixes

* **api:** improve fuzzy matcher for numbered directories and _index targets ([#457](https://github.com/kiwifs/kiwifs/issues/457)) ([e2be6fe](https://github.com/kiwifs/kiwifs/commit/e2be6fe2f93eb1e42ca2c7f7683c579b29a659f3))
* **links:** skip escaped-pipe wiki-links in RewriteLinks ([#459](https://github.com/kiwifs/kiwifs/issues/459)) ([51d68eb](https://github.com/kiwifs/kiwifs/commit/51d68ebe3706209a071cb6e111151ba0e4d7f255))

## [0.19.41](https://github.com/kiwifs/kiwifs/compare/v0.19.40...v0.19.41) (2026-06-29)


### Features

* bookmarks/highlights — colored text highlighting with toolbar panel ([#444](https://github.com/kiwifs/kiwifs/issues/444)) ([7706269](https://github.com/kiwifs/kiwifs/commit/7706269e76420a521e93bb2f9e5d9c6521dfa338))
* **tree:** replace order metadata with natural sort ([#448](https://github.com/kiwifs/kiwifs/issues/448)) ([3b469fa](https://github.com/kiwifs/kiwifs/commit/3b469fae7259aa644cfca8c36e4d08dab3eb20bb))
* **ui:** enhance widget components — AnnotationBar markdown, ArrayView sublabels, MatrixView triangular, GraphEdge labels ([#452](https://github.com/kiwifs/kiwifs/issues/452)) ([a8ac5da](https://github.com/kiwifs/kiwifs/commit/a8ac5da90e82b95d316400babe5c07b79824c59e))


### Bug Fixes

* always-mounted comments + kiwi-colored text selection ([4f50a8e](https://github.com/kiwifs/kiwifs/commit/4f50a8e2f556f599d17baaeaa5346c3c2a5de30f))
* **ci:** auto-merge Cursor agent fix ([#453](https://github.com/kiwifs/kiwifs/issues/453)) ([2c3f5ab](https://github.com/kiwifs/kiwifs/commit/2c3f5ab5ee714de6ba7e13a2388e495b4186e819))
* **tracker:** include problems in nested subfolders ([#449](https://github.com/kiwifs/kiwifs/issues/449)) ([abb8daa](https://github.com/kiwifs/kiwifs/commit/abb8daa52ab0ed65d0493f38bc24e4d8a2f04cda))
* **ui:** MatrixView centerRows supports "start" alignment for staircase grids ([#454](https://github.com/kiwifs/kiwifs/issues/454)) ([9bcbb03](https://github.com/kiwifs/kiwifs/commit/9bcbb03eb11209b193a6dfc18ffebd2b8aa7e5b2))
* **ui:** normalize relative paths in markdown anchor links ([#447](https://github.com/kiwifs/kiwifs/issues/447)) ([f344f2b](https://github.com/kiwifs/kiwifs/commit/f344f2bd0e750fec2b00f5287597dc9d1d781587))
* **ui:** support SPA navigation for standard markdown .md#anchor links ([#446](https://github.com/kiwifs/kiwifs/issues/446)) ([11cfed9](https://github.com/kiwifs/kiwifs/commit/11cfed9b1ca4ca68a5628a7683f28cf5eebc8084))
* **ui:** use correct /me/state route for local state persistence ([#450](https://github.com/kiwifs/kiwifs/issues/450)) ([40b0b30](https://github.com/kiwifs/kiwifs/commit/40b0b308cac9574aa3d479b731aaae9f078dafd6))


### Reverts

* undo post-0.19.40 changes (bookmarks, .me rename, docs) ([a2e6cab](https://github.com/kiwifs/kiwifs/commit/a2e6cab0634694e0ca2563f87dae089b8f4ae994))

## [0.19.40](https://github.com/kiwifs/kiwifs/compare/v0.19.39...v0.19.40) (2026-06-25)


### Features

* add CodeRunner widget for browser-side code execution ([#356](https://github.com/kiwifs/kiwifs/issues/356)) ([99ca02a](https://github.com/kiwifs/kiwifs/commit/99ca02a35925ed5257cd88c1e512df698c2514b7))
* align templates with use cases — add kb, cms, data, log; rename knowledge→memory, prompt-library→prompt ([#408](https://github.com/kiwifs/kiwifs/issues/408)) ([29c241a](https://github.com/kiwifs/kiwifs/commit/29c241aee5deee3e1028b13062004f2a02bd8698))
* **api:** add frontmatter-only PATCH mode for file updates ([#364](https://github.com/kiwifs/kiwifs/issues/364)) ([703b621](https://github.com/kiwifs/kiwifs/commit/703b621619627a862fff04a7c280a5f581f663d2))
* **api:** add word-level diff granularity ([#401](https://github.com/kiwifs/kiwifs/issues/401)) ([a729921](https://github.com/kiwifs/kiwifs/commit/a7299213b0d0e43f5d94546eb682d16550445679)), closes [#333](https://github.com/kiwifs/kiwifs/issues/333)
* **api:** PATCH /api/kiwi/file?merge=frontmatter with If-Match ETag, body preservation, and git commit ([703b621](https://github.com/kiwifs/kiwifs/commit/703b621619627a862fff04a7c280a5f581f663d2))
* **demo:** interactive template gallery on demo.kiwifs.com ([#412](https://github.com/kiwifs/kiwifs/issues/412)) ([e921478](https://github.com/kiwifs/kiwifs/commit/e9214785fcf6a4ce6d19806d19862bf01054a520))
* **demo:** redesign gallery with prominent storybook link and card gradients ([#414](https://github.com/kiwifs/kiwifs/issues/414)) ([1645e15](https://github.com/kiwifs/kiwifs/commit/1645e154bed0c200b9a7415ea643828a0232a024))
* **dql:** add DATE(), NOW(), and BETWEEN temporal evaluation ([#370](https://github.com/kiwifs/kiwifs/issues/370)) ([91ff702](https://github.com/kiwifs/kiwifs/commit/91ff7021d1dbd2b00521d136609233d54fdd6951))
* **dql:** add FLATTEN clause for querying nested arrays ([#342](https://github.com/kiwifs/kiwifs/issues/342)) ([fe6ef5b](https://github.com/kiwifs/kiwifs/commit/fe6ef5bb875d3840111c74a85fa94ba203c34d21))
* **dql:** DATE(), NOW(), BETWEEN temporal evaluation with ISO-8601 comparisons and timezone normalization ([91ff702](https://github.com/kiwifs/kiwifs/commit/91ff7021d1dbd2b00521d136609233d54fdd6951))
* **dql:** FLATTEN dot notation for nested array objects - adds array/object type guards and subfield extraction ([fe6ef5b](https://github.com/kiwifs/kiwifs/commit/fe6ef5bb875d3840111c74a85fa94ba203c34d21))
* **exporter:** MkDocs static site export (Closes [#103](https://github.com/kiwifs/kiwifs/issues/103)) ([#399](https://github.com/kiwifs/kiwifs/issues/399)) ([37be175](https://github.com/kiwifs/kiwifs/commit/37be175902902cd21777db12d687deb8422afce2))
* **importer:** add BibTeX import source (closes [#335](https://github.com/kiwifs/kiwifs/issues/335)) ([f5e7f34](https://github.com/kiwifs/kiwifs/commit/f5e7f3429d79f93f3d3a84f6b86bbe16766eedab))
* **janitor:** add execution staleness rule for runbooks ([#411](https://github.com/kiwifs/kiwifs/issues/411)) ([0b1fabd](https://github.com/kiwifs/kiwifs/commit/0b1fabdbb9467f26a1c929b84998a59d0c3ee4c9))
* **links:** add configurable typed-link indexing for frontmatter fields ([#369](https://github.com/kiwifs/kiwifs/issues/369)) ([96ce165](https://github.com/kiwifs/kiwifs/commit/96ce165e7052208893fbe23af0b5e520450995fc))
* **links:** index supersedes and superseded_by as backlinks (closes [#329](https://github.com/kiwifs/kiwifs/issues/329)) ([bff7827](https://github.com/kiwifs/kiwifs/commit/bff7827994c14fe7a2d5756da2e8c510bcad7669))
* local notes overlay — show .local/ annotations on page ([#440](https://github.com/kiwifs/kiwifs/issues/440)) ([a63eba0](https://github.com/kiwifs/kiwifs/commit/a63eba024cff067d6764829a6cc747cb67073790))
* local-state API + PageTracker widget ([#441](https://github.com/kiwifs/kiwifs/issues/441)) ([2b7ef1c](https://github.com/kiwifs/kiwifs/commit/2b7ef1cd936d852c7b0f2f32423b345ccc2e84f1))
* **mcp:** add kiwi_cite tool for DOI/arXiv metadata fetch (closes [#336](https://github.com/kiwifs/kiwifs/issues/336)) ([243f24c](https://github.com/kiwifs/kiwifs/commit/243f24ce0b928a0d5e8fb131fac9d9bbadc582c8))
* **pipeline:** add auto-sequence FormatWrite hook for directories (closes [#330](https://github.com/kiwifs/kiwifs/issues/330)) ([ddd91bc](https://github.com/kiwifs/kiwifs/commit/ddd91bc7b4c3ba8dba17e6ef88918c8a350fb5fa))
* **pipeline:** add configurable ValidateWrite hooks via config.toml ([#343](https://github.com/kiwifs/kiwifs/issues/343)) ([e3399bd](https://github.com/kiwifs/kiwifs/commit/e3399bda183a5426804a073f4d40627f7d547ca2))
* **pipeline:** config-driven ValidateWrite hooks for append-only and immutable-body guards ([e3399bd](https://github.com/kiwifs/kiwifs/commit/e3399bda183a5426804a073f4d40627f7d547ca2))
* **pipeline:** enforce append_only frontmatter on PUT overwrites ([#400](https://github.com/kiwifs/kiwifs/issues/400)) ([5d6bcee](https://github.com/kiwifs/kiwifs/commit/5d6bcee23fb78871b2806b9d8e3659915091a2bd))
* **pipeline:** monotonic sequence numbering on append (Closes [#338](https://github.com/kiwifs/kiwifs/issues/338)) ([#402](https://github.com/kiwifs/kiwifs/issues/402)) ([a8fe010](https://github.com/kiwifs/kiwifs/commit/a8fe0101333f054dcfd23326531761fc5affbc96))
* **search:** extract template variables at index time ([#403](https://github.com/kiwifs/kiwifs/issues/403)) ([6f1c8b3](https://github.com/kiwifs/kiwifs/commit/6f1c8b3afc112cb9a3242a3dc15d8f7e8335f9fe)), closes [#332](https://github.com/kiwifs/kiwifs/issues/332)
* **ui:** add branding config and feature flags for header views (closes [#344](https://github.com/kiwifs/kiwifs/issues/344), [#345](https://github.com/kiwifs/kiwifs/issues/345)) ([d5b9b3f](https://github.com/kiwifs/kiwifs/commit/d5b9b3f2d2e56ed78ab36319d95c6cbceb37ba86))
* **ui:** add configurable slash commands for editor extensions ([#378](https://github.com/kiwifs/kiwifs/issues/378)) ([e230a21](https://github.com/kiwifs/kiwifs/commit/e230a21228f2a58cdd33693c86992feb79f67bb2))
* **ui:** add configurable slash commands for editor extensions (closes [#351](https://github.com/kiwifs/kiwifs/issues/351)) ([2506a6c](https://github.com/kiwifs/kiwifs/commit/2506a6cc4ac4de4f9d7b2d1630d55022553a649b))
* **ui:** add custom CSS injection via .kiwi/custom.css ([#357](https://github.com/kiwifs/kiwifs/issues/357)) ([6a7c2b7](https://github.com/kiwifs/kiwifs/commit/6a7c2b7bbf054f279dbc903f6d81011be62e2629))
* **ui:** add data structure visualizers and utility widget components ([#320](https://github.com/kiwifs/kiwifs/issues/320)) ([f48381a](https://github.com/kiwifs/kiwifs/commit/f48381acd22fc84672c7b3ecccc6ac200f314642))
* **ui:** add keyboard shortcuts config for custom keybindings ([#358](https://github.com/kiwifs/kiwifs/issues/358)) ([13f8131](https://github.com/kiwifs/kiwifs/commit/13f81312df4a94d5842fd38827c164cf8974907a))
* **ui:** add link-type filter controls to graph view ([#409](https://github.com/kiwifs/kiwifs/issues/409)) ([75fee2c](https://github.com/kiwifs/kiwifs/commit/75fee2cc7f994dcda0899b564857a0fd910cdd52))
* **ui:** add per-user preferences API + wire themeLocked (closes [#346](https://github.com/kiwifs/kiwifs/issues/346), [#353](https://github.com/kiwifs/kiwifs/issues/353)) ([ec76b62](https://github.com/kiwifs/kiwifs/commit/ec76b624a0e5b675889c6b2d7ed7fd7e394071f9))
* **ui:** add sidebar structure config for pinned pages and sections (closes [#350](https://github.com/kiwifs/kiwifs/issues/350)) ([28d9ae6](https://github.com/kiwifs/kiwifs/commit/28d9ae6f97537c87449fccee0bc509aac21198be))
* **ui:** add startup splash / dashboard page config (closes [#354](https://github.com/kiwifs/kiwifs/issues/354)) ([7749570](https://github.com/kiwifs/kiwifs/commit/7749570d0bada5482a92fc4dfdeb4577ad809f2c))
* **ui:** add toolbar composition config to show/hide/reorder buttons (closes [#349](https://github.com/kiwifs/kiwifs/issues/349)) ([a2141fd](https://github.com/kiwifs/kiwifs/commit/a2141fd59d48741f1b9e4321dea574f69336a1ea))
* **ui:** apply workspace theme to published reader pages ([#407](https://github.com/kiwifs/kiwifs/issues/407)) ([f86e293](https://github.com/kiwifs/kiwifs/commit/f86e29372b4956b5c4f1752b89ba5b1717c6ba12))
* **ui:** complete branding config with document.title and regression tests ([#404](https://github.com/kiwifs/kiwifs/issues/404)) ([d47b82d](https://github.com/kiwifs/kiwifs/commit/d47b82dfd2903e3fd38d3712a6f02b5c6689a2ec))
* **workspace:** ship ADR init template with workflow and schema ([#406](https://github.com/kiwifs/kiwifs/issues/406)) ([db2e629](https://github.com/kiwifs/kiwifs/commit/db2e62991432de5b9d5fdadc49b16eda2afb47b1))
* **workspace:** ship prompt library init template and schema (closes [#331](https://github.com/kiwifs/kiwifs/issues/331)) ([b65b058](https://github.com/kiwifs/kiwifs/commit/b65b05878196e35db38ff4de1bc7fcf9bd63d7b4))
* **workspace:** ship research library init template with reading workflow ([#405](https://github.com/kiwifs/kiwifs/issues/405)) ([2904465](https://github.com/kiwifs/kiwifs/commit/2904465c615ad956de9886354902f5ecc668ca81))
* **workspace:** ship runbook init template and frontmatter schema ([#418](https://github.com/kiwifs/kiwifs/issues/418)) ([58a51d3](https://github.com/kiwifs/kiwifs/commit/58a51d393f512cf4e9cf7f297357027c50dc7eb7))


### Bug Fixes

* **ci:** auto-merge Cursor agent fix ([#360](https://github.com/kiwifs/kiwifs/issues/360)) ([ffae2e1](https://github.com/kiwifs/kiwifs/commit/ffae2e1df7d9ddd1bf1f8724347401af5ca17662))
* **ci:** auto-merge Cursor agent fix ([#377](https://github.com/kiwifs/kiwifs/issues/377)) ([aee1097](https://github.com/kiwifs/kiwifs/commit/aee1097b663697fb2a0454daff56c2f1ab2a6a1d))
* **ci:** auto-merge Cursor agent fix ([#393](https://github.com/kiwifs/kiwifs/issues/393)) ([2c59003](https://github.com/kiwifs/kiwifs/commit/2c59003c297f74c0029141d35ec902d93ed9b0ae))
* **ci:** auto-merge Cursor agent fix ([#395](https://github.com/kiwifs/kiwifs/issues/395)) ([11b1d51](https://github.com/kiwifs/kiwifs/commit/11b1d51859e4ce01c2f09776c1520293958eed77))
* **ci:** auto-merge Cursor agent fix ([#417](https://github.com/kiwifs/kiwifs/issues/417)) ([ba0de5c](https://github.com/kiwifs/kiwifs/commit/ba0de5cb154a88949e439ce3e01d66d77e3ac8a8))
* **ci:** unlock spam moderation log before posting tracking comments ([#397](https://github.com/kiwifs/kiwifs/issues/397)) ([769dc1d](https://github.com/kiwifs/kiwifs/commit/769dc1d0fc517ea911be6d48d9029539e6de6aae))
* CodeRunner header — Run button always visible, remove clutter ([ea6f081](https://github.com/kiwifs/kiwifs/commit/ea6f081e42d4b6fab10a4767aef6de530c2369f8))
* **demo:** tweak gallery subtitle wording ([#413](https://github.com/kiwifs/kiwifs/issues/413)) ([98c98c0](https://github.com/kiwifs/kiwifs/commit/98c98c0e31e04919dc30e00807774a9ebb2c495f))
* **dql:** prevent string fallback when comparing temporal values with non-date strings ([#381](https://github.com/kiwifs/kiwifs/issues/381)) ([c84099a](https://github.com/kiwifs/kiwifs/commit/c84099ae3d3107d256bbeb84da22a2b08a8e5332))
* **links:** clear stale typed links and validate typed field names (closes [#323](https://github.com/kiwifs/kiwifs/issues/323)) ([b656867](https://github.com/kiwifs/kiwifs/commit/b65686799584ccd9a3cdf06d9acb3066d39f2802))
* **links:** flatten nested arrays in typed link frontmatter extraction ([3ca5c61](https://github.com/kiwifs/kiwifs/commit/3ca5c61da1fd82b63656cdc07a14c5bcb32999cf))
* move Copy to header, remove pyodide progress text ([33d4aa6](https://github.com/kiwifs/kiwifs/commit/33d4aa60165fdebf5432b4d5f66f40e445612a24))
* move ShikiCode copy button into header ([ec8e506](https://github.com/kiwifs/kiwifs/commit/ec8e5060f9a1063c139124151b9b2032ce23d235))
* redesign CodeRunner to match ShikiCode visual style ([#359](https://github.com/kiwifs/kiwifs/issues/359)) ([162703e](https://github.com/kiwifs/kiwifs/commit/162703e3ace1a2e053abe3c2d1e845f025968474))
* render URL frontmatter values as clickable links ([d235488](https://github.com/kiwifs/kiwifs/commit/d235488c18a161c12696c3614e1b6cfbd67206d4))
* **spaces:** wire MCP handler into dynamically created spaces ([516c3f7](https://github.com/kiwifs/kiwifs/commit/516c3f7c9116dde350c012463e8949e5f3ee2c90))
* **test:** skip Elasticsearch integration test when image is not cached ([16b0fb3](https://github.com/kiwifs/kiwifs/commit/16b0fb3943bba162c5782ebcb4ac9c9f20e76482))
* **toc:** make ON THIS PAGE nav scrollable when content overflows ([#439](https://github.com/kiwifs/kiwifs/issues/439)) ([42deab3](https://github.com/kiwifs/kiwifs/commit/42deab31c070ca9eae367083d410cb6fae47bda0))
* **toc:** reduce max-height from calc(100vh-6rem) to 60vh ([254385e](https://github.com/kiwifs/kiwifs/commit/254385e4b5073689501742c5b73af037d5acec9a))
* **ui:** priority-dismiss overlays on Escape for keybindings ([58f567a](https://github.com/kiwifs/kiwifs/commit/58f567ab6a53c12edbad439672f059c464e69039)), closes [#355](https://github.com/kiwifs/kiwifs/issues/355)
* **ui:** tone down inline #tag badge — use muted colors instead of primary ([#415](https://github.com/kiwifs/kiwifs/issues/415)) ([517b3bc](https://github.com/kiwifs/kiwifs/commit/517b3bc07e471f76a4a8c2eb56c25673743ce7de))
* **webui:** wire injectBranding and remove unused imports ([02d767f](https://github.com/kiwifs/kiwifs/commit/02d767fa15a3e234e626b0c45022addeb9bca8d4))
* **workspace:** preserve ADR frontmatter on workflow advance ([#410](https://github.com/kiwifs/kiwifs/issues/410)) ([c4deecd](https://github.com/kiwifs/kiwifs/commit/c4deecde77cf080b649ab9ffac8a9d01d46abeb1)), closes [#328](https://github.com/kiwifs/kiwifs/issues/328)

## [0.19.39](https://github.com/kiwifs/kiwifs/compare/v0.19.38...v0.19.39) (2026-06-15)


### Bug Fixes

* **links:** CommonMark-compliant extraction and contradicts normalization ([#318](https://github.com/kiwifs/kiwifs/issues/318)) ([a2405de](https://github.com/kiwifs/kiwifs/commit/a2405def34360450600a12fa731af4b44ff1946e))

## [0.19.38](https://github.com/kiwifs/kiwifs/compare/v0.19.37...v0.19.38) (2026-06-15)


### Features

* **memory:** index contradicts frontmatter as backlinks ([#310](https://github.com/kiwifs/kiwifs/issues/310)) ([acc49b0](https://github.com/kiwifs/kiwifs/commit/acc49b0ad30cc0c9baac57d6b6f3f4a4efb3468b))


### Bug Fixes

* **serve:** mount MCP Streamable HTTP on main server ([#315](https://github.com/kiwifs/kiwifs/issues/315)) ([95c287f](https://github.com/kiwifs/kiwifs/commit/95c287fb5360d78a4511bf694e04df3a921df19c))

## [0.19.37](https://github.com/kiwifs/kiwifs/compare/v0.19.36...v0.19.37) (2026-06-14)


### Bug Fixes

* **links:** skip wikilinks inside indented code blocks ([#309](https://github.com/kiwifs/kiwifs/issues/309)) ([e41a762](https://github.com/kiwifs/kiwifs/commit/e41a762fdb69df0056feab359efebf4f02592506))

## [0.19.36](https://github.com/kiwifs/kiwifs/compare/v0.19.35...v0.19.36) (2026-06-14)


### Features

* **api:** add content negotiation to public reader endpoint ([#307](https://github.com/kiwifs/kiwifs/issues/307)) ([d3686da](https://github.com/kiwifs/kiwifs/commit/d3686da8092130bbf2023e855f703b5eec2dbcbc))
* **memory:** add coverage, freshness, and scope metrics to report ([#304](https://github.com/kiwifs/kiwifs/issues/304)) ([e8237d4](https://github.com/kiwifs/kiwifs/commit/e8237d4041617f7c5b0a86b0e420eedc182efc56)), closes [#258](https://github.com/kiwifs/kiwifs/issues/258)

## [0.19.35](https://github.com/kiwifs/kiwifs/compare/v0.19.34...v0.19.35) (2026-06-13)


### Bug Fixes

* **lint:** skip wikilinks inside code blocks and inline code ([#305](https://github.com/kiwifs/kiwifs/issues/305)) ([562047d](https://github.com/kiwifs/kiwifs/commit/562047d2f84e1d1ef534592993a5287337e68376)), closes [#301](https://github.com/kiwifs/kiwifs/issues/301)

## [0.19.34](https://github.com/kiwifs/kiwifs/compare/v0.19.33...v0.19.34) (2026-06-10)


### Bug Fixes

* **embed:** recover from panic in tokenizer library on malformed JSON ([#294](https://github.com/kiwifs/kiwifs/issues/294)) ([a7eb050](https://github.com/kiwifs/kiwifs/commit/a7eb0508bd2733fbbdd52e7cf92a382cc33728ef))

## [0.19.33](https://github.com/kiwifs/kiwifs/compare/v0.19.32...v0.19.33) (2026-06-10)


### Features

* **search:** complete ONNX embedder acceptance for issue [#102](https://github.com/kiwifs/kiwifs/issues/102) ([#290](https://github.com/kiwifs/kiwifs/issues/290)) ([0ccaf1e](https://github.com/kiwifs/kiwifs/commit/0ccaf1e7fe6f5130ab7b9c54a302ff507770c6ae))

## [0.19.32](https://github.com/kiwifs/kiwifs/compare/v0.19.31...v0.19.32) (2026-06-10)


### Bug Fixes

* **ci:** auto-merge Cursor agent fix ([#289](https://github.com/kiwifs/kiwifs/issues/289)) ([f87a286](https://github.com/kiwifs/kiwifs/commit/f87a28695b6a6cd5a8ce470674c6669882b73497))

## [0.19.31](https://github.com/kiwifs/kiwifs/compare/v0.19.30...v0.19.31) (2026-06-10)


### Features

* **ui:** add Shiki syntax highlighting to CodeHighlight widget ([1810ebf](https://github.com/kiwifs/kiwifs/commit/1810ebfee66767f3a2f0b8e3469866e33d4bb170))


### Bug Fixes

* **ui:** strip wiki link syntax from ToC heading text ([a7ceadf](https://github.com/kiwifs/kiwifs/commit/a7ceadf2b91de027842059cb3d1352e02b5d9eef))

## [0.19.30](https://github.com/kiwifs/kiwifs/compare/v0.19.29...v0.19.30) (2026-06-10)


### Features

* **ui:** widget:live playback engine, reusable components, and cache fix ([#287](https://github.com/kiwifs/kiwifs/issues/287)) ([01425e3](https://github.com/kiwifs/kiwifs/commit/01425e3828e005ddffd603110805b9db439c11a9))


### Bug Fixes

* **ui:** remove gap between code block header and content ([#285](https://github.com/kiwifs/kiwifs/issues/285)) ([1750db6](https://github.com/kiwifs/kiwifs/commit/1750db6481dc4aa90e1e4c7ba8fb7d5967c7bd24))

## [0.19.29](https://github.com/kiwifs/kiwifs/compare/v0.19.28...v0.19.29) (2026-06-10)


### Features

* **ui:** add widget system for embedding React components in markdown ([#281](https://github.com/kiwifs/kiwifs/issues/281)) ([195d481](https://github.com/kiwifs/kiwifs/commit/195d481aed06f44fac9cfbf6f0d01c6940ee0b90))
* **ui:** add widget:live (react-live) and playback engine ([#284](https://github.com/kiwifs/kiwifs/issues/284)) ([539f25a](https://github.com/kiwifs/kiwifs/commit/539f25aaa57ef6ca6c490c5fdd0cfbbf390df69c))

## [0.19.28](https://github.com/kiwifs/kiwifs/compare/v0.19.27...v0.19.28) (2026-06-09)


### Bug Fixes

* **ui:** allow folder collapse toggle in KiwiTree ([#280](https://github.com/kiwifs/kiwifs/issues/280)) ([ccb7bb4](https://github.com/kiwifs/kiwifs/commit/ccb7bb4018fea4f2fec6e5a941f76c65dea1dde1))

## [0.19.27](https://github.com/kiwifs/kiwifs/compare/v0.19.26...v0.19.27) (2026-06-09)


### Bug Fixes

* **exporter:** handle code blocks, deep nav hierarchy, and anchors in MkDocs export ([#278](https://github.com/kiwifs/kiwifs/issues/278)) ([d2162f8](https://github.com/kiwifs/kiwifs/commit/d2162f886eca77130a6dc1275ea5325af8d03798))

## [0.19.26](https://github.com/kiwifs/kiwifs/compare/v0.19.25...v0.19.26) (2026-06-09)


### Features

* **exporter:** add MkDocs static site project export ([#275](https://github.com/kiwifs/kiwifs/issues/275)) ([ae83920](https://github.com/kiwifs/kiwifs/commit/ae839203f476b4717f75441e0a888e1d81abf881))


### Bug Fixes

* **api:** handle copied public page title suffixes ([#276](https://github.com/kiwifs/kiwifs/issues/276)) ([d6d0d9b](https://github.com/kiwifs/kiwifs/commit/d6d0d9b8de239880e5296e703d52ed3471143d7f))

## [0.19.25](https://github.com/kiwifs/kiwifs/compare/v0.19.24...v0.19.25) (2026-06-06)


### Features

* **search:** add scope filter to search APIs ([#271](https://github.com/kiwifs/kiwifs/issues/271)) ([b92f982](https://github.com/kiwifs/kiwifs/commit/b92f982a164521678d50af3549ddf0dd9ec34c01))

## [0.19.24](https://github.com/kiwifs/kiwifs/compare/v0.19.23...v0.19.24) (2026-06-06)


### Bug Fixes

* **importer:** make ExtractKeywords deterministic for single-doc corpus ([#267](https://github.com/kiwifs/kiwifs/issues/267)) ([2f649fa](https://github.com/kiwifs/kiwifs/commit/2f649fa29471839e11fa1842ceaeb71a11058d86))

## [0.19.23](https://github.com/kiwifs/kiwifs/compare/v0.19.22...v0.19.23) (2026-06-06)


### Bug Fixes

* **janitor:** TTL overflow, malformed date warnings, error count, root validation, search case ([#268](https://github.com/kiwifs/kiwifs/issues/268)) ([b5fb62a](https://github.com/kiwifs/kiwifs/commit/b5fb62abcbb68953c138f50a92a816a5f933ab7a))

## [0.19.22](https://github.com/kiwifs/kiwifs/compare/v0.19.21...v0.19.22) (2026-06-06)


### Features

* **import:** rewrite Confluence export page links to wiki paths ([#249](https://github.com/kiwifs/kiwifs/issues/249)) ([b7459b1](https://github.com/kiwifs/kiwifs/commit/b7459b11aecf4afde20303c81f5134ed2ca2c25a))
* **memory:** add memory_status frontmatter indexing and search filtering ([#261](https://github.com/kiwifs/kiwifs/issues/261)) ([1f346f1](https://github.com/kiwifs/kiwifs/commit/1f346f1f44960c6b2a3506f24207309cf94c8640))

## [0.19.21](https://github.com/kiwifs/kiwifs/compare/v0.19.20...v0.19.21) (2026-06-05)


### Bug Fixes

* **import:** schema path, wizard routing, binary attachments, img tags, panel macro ([#247](https://github.com/kiwifs/kiwifs/issues/247)) ([b88f123](https://github.com/kiwifs/kiwifs/commit/b88f123823fd6205d77e666b5178f692fa3923ea))

## [0.19.20](https://github.com/kiwifs/kiwifs/compare/v0.19.19...v0.19.20) (2026-06-05)


### Features

* **import:** save inferred schema to .kiwi/schemas ([#236](https://github.com/kiwifs/kiwifs/issues/236)) ([c62b221](https://github.com/kiwifs/kiwifs/commit/c62b221170aa811073044d74c3f6ff84ad3a30f5))

## [0.19.19](https://github.com/kiwifs/kiwifs/compare/v0.19.18...v0.19.19) (2026-06-05)


### Bug Fixes

* **update:** handle platform-suffixed binary names + add test coverage ([#244](https://github.com/kiwifs/kiwifs/issues/244)) ([cbd7203](https://github.com/kiwifs/kiwifs/commit/cbd720300740a81247bf6c650e05f84ef5a73fe3))

## [0.19.18](https://github.com/kiwifs/kiwifs/compare/v0.19.17...v0.19.18) (2026-06-05)


### Bug Fixes

* **update:** match actual asset names and extract binary from archive ([#242](https://github.com/kiwifs/kiwifs/issues/242)) ([abbedf9](https://github.com/kiwifs/kiwifs/commit/abbedf9a4485e1afc33211650b933493553c75f6))

## [0.19.17](https://github.com/kiwifs/kiwifs/compare/v0.19.16...v0.19.17) (2026-06-04)


### Bug Fixes

* **import:** use native JSON types for schema inference ([#233](https://github.com/kiwifs/kiwifs/issues/233)) ([8a2aaec](https://github.com/kiwifs/kiwifs/commit/8a2aaecedfbba85c9cb2f0bb0172e268c611c3d9))

## [0.19.16](https://github.com/kiwifs/kiwifs/compare/v0.19.15...v0.19.16) (2026-06-04)


### Features

* **kanban:** show blocked-by dependencies on workflow board ([#230](https://github.com/kiwifs/kiwifs/issues/230)) ([ebda43e](https://github.com/kiwifs/kiwifs/commit/ebda43e1a267e81e0e5fda88e9251892b29866e8))
* **mcp:** add kiwi_task_create and kiwi_task_progress tools ([#225](https://github.com/kiwifs/kiwifs/issues/225)) ([7c6f896](https://github.com/kiwifs/kiwifs/commit/7c6f8964876ce5c1e0f4ace7efb925e1c3f47d9d))
* **workspace:** ship default tasks workflow and task template ([#224](https://github.com/kiwifs/kiwifs/issues/224)) ([55f27ce](https://github.com/kiwifs/kiwifs/commit/55f27ce8157369f50702a9baa1c906cb284b756d))


### Bug Fixes

* **mcp:** correct appendTaskProgress slice indexing that duplicated content ([#228](https://github.com/kiwifs/kiwifs/issues/228)) ([cca26bf](https://github.com/kiwifs/kiwifs/commit/cca26bf1e94cc7ffe5d1165f9bb9ae618141a88f))

## [0.19.15](https://github.com/kiwifs/kiwifs/compare/v0.19.14...v0.19.15) (2026-06-04)


### Features

* **rules:** add Cursor team-wiki skill export format ([#222](https://github.com/kiwifs/kiwifs/issues/222)) ([80c8e50](https://github.com/kiwifs/kiwifs/commit/80c8e50f3640bf2d6869aa436dce5fd07dd54ada))

## [0.19.14](https://github.com/kiwifs/kiwifs/compare/v0.19.13...v0.19.14) (2026-06-03)


### Bug Fixes

* **ui:** keep frontmatter panel in DOM for valid aria-controls target ([#220](https://github.com/kiwifs/kiwifs/issues/220)) ([a7a0a71](https://github.com/kiwifs/kiwifs/commit/a7a0a711181a4e7fba31e0ca04070567d4ff29f2))

## [0.19.13](https://github.com/kiwifs/kiwifs/compare/v0.19.12...v0.19.13) (2026-06-03)


### Bug Fixes

* **ui:** defer visual editor aria-label until view DOM is ready ([#218](https://github.com/kiwifs/kiwifs/issues/218)) ([0682cb7](https://github.com/kiwifs/kiwifs/commit/0682cb78e598b0bc20b496eef36b585cf78fe6c4))

## [0.19.12](https://github.com/kiwifs/kiwifs/compare/v0.19.11...v0.19.12) (2026-06-03)


### Features

* **search:** add ONNX local embedder ([#213](https://github.com/kiwifs/kiwifs/issues/213)) ([165b871](https://github.com/kiwifs/kiwifs/commit/165b8716d6a2b3a78179645a326461b2f3f3821c))
* **ui:** add watch dialog with API-backed persistence and channel selection ([d462875](https://github.com/kiwifs/kiwifs/commit/d4628753ab4abb0dfac0ec16a1b7259e438d5ace))
* **ui:** green active state for host page action buttons ([b70756a](https://github.com/kiwifs/kiwifs/commit/b70756a54c7e6f8659ea98a0cd574c9d0063c4ef))


### Bug Fixes

* **importer:** handle Confluence inline elements, task lists, and formatting ([#212](https://github.com/kiwifs/kiwifs/issues/212)) ([9e83581](https://github.com/kiwifs/kiwifs/commit/9e83581e26a59437fab1bd5d998234dd794bfe92))
* **importer:** preserve Unicode in slugs and use KiwiFS callout format ([#211](https://github.com/kiwifs/kiwifs/issues/211)) ([38bcef7](https://github.com/kiwifs/kiwifs/commit/38bcef7ff9e1c49d67e54df5b34abf7a86265799))
* **importer:** use correct REST endpoint for Confluence attachment downloads ([#210](https://github.com/kiwifs/kiwifs/issues/210)) ([6a0c9f7](https://github.com/kiwifs/kiwifs/commit/6a0c9f72f16e2b9b6f48ae2854b50754145b84d1))
* **search:** stabilize rollup test with wider time margin ([c132cdc](https://github.com/kiwifs/kiwifs/commit/c132cdcd49062de69310e69a7710def554b81f10))
* **ui:** improve editor accessibility and keyboard navigation ([#214](https://github.com/kiwifs/kiwifs/issues/214)) ([e5a8bc3](https://github.com/kiwifs/kiwifs/commit/e5a8bc34ec2ba2aa2b7e9355819951eb5963aaec))
* **ui:** simplify watch dialog, remove per-page channel selection ([8a0b506](https://github.com/kiwifs/kiwifs/commit/8a0b506961f86bca54bde2fd1917c76da0c463d5))
* **ui:** use tree-level scrollTo instead of node-level ([b7a5ccd](https://github.com/kiwifs/kiwifs/commit/b7a5ccdccb12c5690d60b52686abe66f3d8949e5))
* update watch dialog hint text for header integrations ([8a62f2a](https://github.com/kiwifs/kiwifs/commit/8a62f2a4ab8c27d8f7e178c796c798080716f06b))

## [0.19.11](https://github.com/kiwifs/kiwifs/compare/v0.19.10...v0.19.11) (2026-06-02)


### Features

* **ui:** add page watch/unwatch button ([#207](https://github.com/kiwifs/kiwifs/issues/207)) ([e06c356](https://github.com/kiwifs/kiwifs/commit/e06c356ac288799efc3fbe4e7d060a5618f3dce3))

## [0.19.10](https://github.com/kiwifs/kiwifs/compare/v0.19.9...v0.19.10) (2026-06-02)


### Features

* **tree:** add ordered drag-and-drop navigation ([#205](https://github.com/kiwifs/kiwifs/issues/205)) ([0640192](https://github.com/kiwifs/kiwifs/commit/0640192a5511ec385c0a68eb74cfe2e4a46e88e2))

## [0.19.9](https://github.com/kiwifs/kiwifs/compare/v0.19.8...v0.19.9) (2026-05-31)


### Features

* replace Print/Save as PDF with Typst-powered Export as PDF ([#196](https://github.com/kiwifs/kiwifs/issues/196)) ([3e90d0e](https://github.com/kiwifs/kiwifs/commit/3e90d0e5afe62a5a4d648213b53d7a6fc7290102))

## [0.19.8](https://github.com/kiwifs/kiwifs/compare/v0.19.7...v0.19.8) (2026-05-30)


### Features

* rename Team Wiki → Wiki, add README scaffold to init ([2c8d330](https://github.com/kiwifs/kiwifs/commit/2c8d33054fe10e3795069779845552dfcca1d567))
* **templates:** flesh out all init templates with richer scaffolding ([9a1ef39](https://github.com/kiwifs/kiwifs/commit/9a1ef3979173c45adf874d85050f4b2a79d0aec4))


### Bug Fixes

* add root redirect to /storybook/ on GitHub Pages ([ce6d6d3](https://github.com/kiwifs/kiwifs/commit/ce6d6d327d70054dac7eca5bb3019aeaba02996b))
* add root redirect to /storybook/ on GitHub Pages ([ac07c1a](https://github.com/kiwifs/kiwifs/commit/ac07c1a2e707389e440b8ad53cd0eaa34a2aa6c9))
* replace root redirect with index page, update demo links ([1e06fca](https://github.com/kiwifs/kiwifs/commit/1e06fca55bee779c9a4fb681e8a9f9920a6954f9))

## [0.19.7](https://github.com/kiwifs/kiwifs/compare/v0.19.6...v0.19.7) (2026-05-29)


### Features

* **spaces:** add init-templates API and template-aware space creation ([#192](https://github.com/kiwifs/kiwifs/issues/192)) ([5c8961a](https://github.com/kiwifs/kiwifs/commit/5c8961a6254171458dd8bc7ec1beda05ddfa185c))

## [0.19.6](https://github.com/kiwifs/kiwifs/compare/v0.19.5...v0.19.6) (2026-05-29)


### Features

* add team-wiki init template and workflow pages ([#190](https://github.com/kiwifs/kiwifs/issues/190)) ([e748b40](https://github.com/kiwifs/kiwifs/commit/e748b405b8077620223aeae56bda4987d00f6103))
* **ui:** add Storybook stories for Graph and Bases views ([#188](https://github.com/kiwifs/kiwifs/issues/188)) ([2458ef4](https://github.com/kiwifs/kiwifs/commit/2458ef41bfe9d13f9092fdd91167478894f8d6bf))

## [0.19.5](https://github.com/kiwifs/kiwifs/compare/v0.19.4...v0.19.5) (2026-05-29)


### Features

* **ui:** add graph link visibility controls ([#185](https://github.com/kiwifs/kiwifs/issues/185)) ([5517913](https://github.com/kiwifs/kiwifs/commit/55179132e507de6d46f8ba83fe10da58eaa00c97))


### Bug Fixes

* **ui:** prevent duplicate source editor saves ([#186](https://github.com/kiwifs/kiwifs/issues/186)) ([a530bce](https://github.com/kiwifs/kiwifs/commit/a530bce60514c211c50e8298cfe682c3bbe72a50))

## [0.19.4](https://github.com/kiwifs/kiwifs/compare/v0.19.3...v0.19.4) (2026-05-28)


### Features

* **ui:** make editor title editable ([#183](https://github.com/kiwifs/kiwifs/issues/183)) ([134b6ff](https://github.com/kiwifs/kiwifs/commit/134b6ff910e14c7ad2c7b0b38a1d47a849f7026b))

## [0.19.3](https://github.com/kiwifs/kiwifs/compare/v0.19.2...v0.19.3) (2026-05-27)


### Features

* add published page visibility and management ([#161](https://github.com/kiwifs/kiwifs/issues/161)) ([cb12bf2](https://github.com/kiwifs/kiwifs/commit/cb12bf228136f6cbd9d61caf650408f15d032f03))
* enhanced canvas API, React Flow renderer, and IDE-like file tree ([2c99913](https://github.com/kiwifs/kiwifs/commit/2c9991353a21a9cdf3902d8e36d895bd19e40876))
* **export:** add --webhook flag for post-export notifications ([#179](https://github.com/kiwifs/kiwifs/issues/179)) ([cee3429](https://github.com/kiwifs/kiwifs/commit/cee34290ce6a575e5ba219c411585c228a84b68b))
* **search:** add "did you mean" suggestions on zero results ([#175](https://github.com/kiwifs/kiwifs/issues/175)) ([de803bf](https://github.com/kiwifs/kiwifs/commit/de803bfac7aec411e484a18a3ac1ebe617464428))
* **ui:** add whiteboard view and expand Flow canvas ([016794b](https://github.com/kiwifs/kiwifs/commit/016794b9e78b672d31b8c9e226c58466a24d0a3e))


### Bug Fixes

* **ci:** add infra filter to trigger full CI on Dockerfile/workflow changes ([5a3ee5e](https://github.com/kiwifs/kiwifs/commit/5a3ee5ed9269327cee69aefa456804f85e47ce43))
* **ci:** always build UI when Go changes (needed for //go:embed ui/dist) ([b3f4663](https://github.com/kiwifs/kiwifs/commit/b3f4663004b692991c21001e202a77bcdbf3bdc4))
* **ci:** auto-merge Cursor agent fix ([#172](https://github.com/kiwifs/kiwifs/issues/172)) ([dbdb905](https://github.com/kiwifs/kiwifs/commit/dbdb905c5c647797fb08b9ddba12930a2183b3b6))
* **editor:** block mode toggle while save is in progress ([617d056](https://github.com/kiwifs/kiwifs/commit/617d056024510d8f3e078f5fc7373641d9aba870))
* published page highlight for virtualDir nodes and bulk response consistency ([63ffb2d](https://github.com/kiwifs/kiwifs/commit/63ffb2d166b20150686d8b192dcc235ccb8435d4))
* resolve good-first-issues [#11](https://github.com/kiwifs/kiwifs/issues/11), [#127](https://github.com/kiwifs/kiwifs/issues/127), [#128](https://github.com/kiwifs/kiwifs/issues/128), [#136](https://github.com/kiwifs/kiwifs/issues/136), [#158](https://github.com/kiwifs/kiwifs/issues/158) ([#180](https://github.com/kiwifs/kiwifs/issues/180)) ([866c8f2](https://github.com/kiwifs/kiwifs/commit/866c8f2be0cc053166f3c8ae943c67121332bfb0))
* **ui:** clean up dead code from Mermaid Shadow DOM migration ([5010860](https://github.com/kiwifs/kiwifs/commit/5010860daecbb47aff8df44df6aadc09e4ec7f76))
* **ui:** clean up dead code from Mermaid Shadow DOM migration ([1276790](https://github.com/kiwifs/kiwifs/commit/12767901d7fbda564e93de8f2641858ca8d75734))
* **ui:** improve OS file drag-and-drop in file tree ([98f087f](https://github.com/kiwifs/kiwifs/commit/98f087faec8e07b6a2abae6f9077c254967bc857))
* **ui:** preserve Mermaid diagram themes ([c8c28ec](https://github.com/kiwifs/kiwifs/commit/c8c28ec96737a9be104c7c102a8f01a686399730))
* **ui:** preserve Mermaid diagram themes ([8eddd5b](https://github.com/kiwifs/kiwifs/commit/8eddd5bf8636bc0967e2332e309b353977da051a))
* **ui:** remove unused dragTarget prop from TreeNode ([#135](https://github.com/kiwifs/kiwifs/issues/135)) ([30344ec](https://github.com/kiwifs/kiwifs/commit/30344eced04021dc83a448cebb4ddae8549d206a))
* **ui:** resolve TypeScript errors breaking CI build ([#144](https://github.com/kiwifs/kiwifs/issues/144)) ([ac883fe](https://github.com/kiwifs/kiwifs/commit/ac883fe0ed5a8eb203ad31763c41ddc37d85e7ab))
* **ui:** use [@kw](https://github.com/kw) import for cn in MarkdownSourceEditor ([2d237cc](https://github.com/kiwifs/kiwifs/commit/2d237ccf196921ee4984a81f9a99c71c56e3da4d))
* **ui:** wiki-links navigate to correct page instead of reloading ([#182](https://github.com/kiwifs/kiwifs/issues/182)) ([57afb54](https://github.com/kiwifs/kiwifs/commit/57afb54a8caf86b5fc45c2084b51172c4ee9ad2b)), closes [#181](https://github.com/kiwifs/kiwifs/issues/181)
* wrap Storybook stories in TooltipProvider ([c310749](https://github.com/kiwifs/kiwifs/commit/c3107499fd3a887d499bc5ccd21d70321b8d5e7c))

## [0.19.2](https://github.com/kiwifs/kiwifs/compare/v0.19.1...v0.19.2) (2026-05-20)


### Features

* Airbyte Cloud API support + phase-1 source registry cleanup ([7a95eaf](https://github.com/kiwifs/kiwifs/commit/7a95eaf648eebddfa505fb25b6e2081a1668011d))
* analytics v2 — time-bucketed storage, trends, content gaps, source breakdown ([66be9bd](https://github.com/kiwifs/kiwifs/commit/66be9bd7f63dd5200123a569927ed4d16a4a49f8))
* auto-sync for live data sources ([cfb05b1](https://github.com/kiwifs/kiwifs/commit/cfb05b1c5f99dc21a26a3a57a7f7b7dbaceb6815))
* complete page view analytics with UI and engagement dashboard ([f3e106c](https://github.com/kiwifs/kiwifs/commit/f3e106c726b56c2b60ab5ae7903e4ad77968ad84))
* document export (PDF/HTML/slides/site) + importer full-sync ([c0cd7d8](https://github.com/kiwifs/kiwifs/commit/c0cd7d81c8285835482840c2325280a33c4af483))
* document export, analytics, protocol health, webhook signing + community PRs ([f786c05](https://github.com/kiwifs/kiwifs/commit/f786c055a15d8fe1d3e285637290907984e307a3))
* explode RTDB key/value records into individual documents ([2e8c5c9](https://github.com/kiwifs/kiwifs/commit/2e8c5c931853b8b038263b2259e2f7832c295827))
* include protocol health in readiness ([bad8d44](https://github.com/kiwifs/kiwifs/commit/bad8d446baab8c91e12235da9e400decdabc8582))
* page view analytics — engagement dashboard and UI ([c8e0f5c](https://github.com/kiwifs/kiwifs/commit/c8e0f5c848b9cd70f994665a7cb206b9cb0abd61))
* paginate memory report ([3a81987](https://github.com/kiwifs/kiwifs/commit/3a81987e722c3783c5f9edbea5ccc93b84d89ef7))
* proper dialog UI for data sources panel ([b9abd4b](https://github.com/kiwifs/kiwifs/commit/b9abd4ba693bab1a94e732cab286e4d74409eac4))
* sign and record webhook deliveries ([248d3d8](https://github.com/kiwifs/kiwifs/commit/248d3d8259289da2eddadf085497ef9c5a205043))
* track failed search analytics ([14123fa](https://github.com/kiwifs/kiwifs/commit/14123fade8a9cbaa25da0db5b261fe80347a622f))
* track page view analytics ([58bba25](https://github.com/kiwifs/kiwifs/commit/58bba254c9ff657dd0101b627a02821c6c715da1))


### Bug Fixes

* add airbyte fields to previewRequest for Airbyte source imports ([905d0f4](https://github.com/kiwifs/kiwifs/commit/905d0f4832d28caa97fdfdb43d42beaf4db2296f))
* harden docexport frontmatter parsing, add tests, remove duplication ([0091eee](https://github.com/kiwifs/kiwifs/commit/0091eeef2ce31fcf242a9047bc9480ce2a3d693a))
* make airbyte config temp files world-readable for docker mounts ([ebd82d0](https://github.com/kiwifs/kiwifs/commit/ebd82d0304460dfdb374dd5522f3840d6de9d05e))
* move firestore to native backend, add FirestoreForm UI ([c251539](https://github.com/kiwifs/kiwifs/commit/c2515390f9a46440349c9e3b22fe492bb4d6150c))
* nil guard for PageViews in engagement stats ([c3cbfba](https://github.com/kiwifs/kiwifs/commit/c3cbfbabd45c77ff368e19e64520aac3ee4010c3))
* **tests:** update registry tests to match phase-1 source changes ([06a2532](https://github.com/kiwifs/kiwifs/commit/06a253296714e58e2237a97789d9270b85053253))
* UI bugs in import wizard ([d189f58](https://github.com/kiwifs/kiwifs/commit/d189f588a16a756c1237fbd15c6e64fde4a7995f))
* update test assertion for new markdown table format ([e19ff38](https://github.com/kiwifs/kiwifs/commit/e19ff3826707494aec4d500d61fb225269c02f2f))
* webhook retry test race condition ([dbe9ffd](https://github.com/kiwifs/kiwifs/commit/dbe9ffd0b9db72ed13049cb7ff4f2911adf76c75))

## [0.19.1](https://github.com/kiwifs/kiwifs/compare/v0.19.0...v0.19.1) (2026-05-18)


### Features

* Airbyte protocol importer, import API, and kanban Storybook stories ([1643f54](https://github.com/kiwifs/kiwifs/commit/1643f54de37c435d692a99f254225e94beff23eb))
* **ui:** add 3D knowledge graph view ([94ab1aa](https://github.com/kiwifs/kiwifs/commit/94ab1aa9c1d5b2f62bf3460d0f34b00ba1acff57))
* **ui:** add glow effects to 2D and 3D knowledge graph ([2e5907f](https://github.com/kiwifs/kiwifs/commit/2e5907f89798390af38b466ceccc9b2a9aca9755))
* **ui:** add JSON/CSV/SQLite to import wizard and use SourceIcon SVGs ([5d36ee1](https://github.com/kiwifs/kiwifs/commit/5d36ee19af6d4589680afe7d685d1466c19bf195))
* **ui:** dynamic Airbyte spec and stream discovery in import wizard ([0d5d27f](https://github.com/kiwifs/kiwifs/commit/0d5d27f2ecbdb91f8d5021b476ae3d52d75b1eb7))


### Bug Fixes

* correct workflow transitions type in kanban stories ([6a273da](https://github.com/kiwifs/kiwifs/commit/6a273dae2745bc818428e30f1b3e67785431e651))
* normalize Unicode MCP paths ([7298ee3](https://github.com/kiwifs/kiwifs/commit/7298ee3ec205544b8d177d2e9d58f001630209fe))
* support CJK paths in MCP tools ([fd75675](https://github.com/kiwifs/kiwifs/commit/fd756755fce795472ae3d66e4a607f4a896e2383))
* **ui:** make 3d graph links visible ([474d9dc](https://github.com/kiwifs/kiwifs/commit/474d9dc788ae707477d3de41280ac66ec13257ab))
* **ui:** stabilize force graph hover updates ([a07ad78](https://github.com/kiwifs/kiwifs/commit/a07ad78ca862fba8012abf5d4fd082126433b36a))

## [0.17.4](https://github.com/kiwifs/kiwifs/compare/v0.17.3...v0.17.4) (2026-05-18)


### Features

* Airbyte protocol importer, import API, and kanban Storybook stories ([1643f54](https://github.com/kiwifs/kiwifs/commit/1643f54de37c435d692a99f254225e94beff23eb))
* per-page publish with public reader view ([9ba2a59](https://github.com/kiwifs/kiwifs/commit/9ba2a590b35a8b0c4ceaad1cf67ec98a1e4092b9))
* **ui:** add 3D knowledge graph view ([94ab1aa](https://github.com/kiwifs/kiwifs/commit/94ab1aa9c1d5b2f62bf3460d0f34b00ba1acff57))
* **ui:** add glow effects to 2D and 3D knowledge graph ([2e5907f](https://github.com/kiwifs/kiwifs/commit/2e5907f89798390af38b466ceccc9b2a9aca9755))
* **ui:** add JSON/CSV/SQLite to import wizard and use SourceIcon SVGs ([5d36ee1](https://github.com/kiwifs/kiwifs/commit/5d36ee19af6d4589680afe7d685d1466c19bf195))
* **ui:** dynamic Airbyte spec and stream discovery in import wizard ([0d5d27f](https://github.com/kiwifs/kiwifs/commit/0d5d27f2ecbdb91f8d5021b476ae3d52d75b1eb7))


### Bug Fixes

* address kanban refactor review feedback ([99a0b63](https://github.com/kiwifs/kiwifs/commit/99a0b635d8c9bf121c18e11e4aeb0be858db4b9e))
* correct workflow transitions type in kanban stories ([6a273da](https://github.com/kiwifs/kiwifs/commit/6a273dae2745bc818428e30f1b3e67785431e651))
* normalize Unicode MCP paths ([7298ee3](https://github.com/kiwifs/kiwifs/commit/7298ee3ec205544b8d177d2e9d58f001630209fe))
* support CJK paths in MCP tools ([fd75675](https://github.com/kiwifs/kiwifs/commit/fd756755fce795472ae3d66e4a607f4a896e2383))
* **ui:** make 3d graph links visible ([474d9dc](https://github.com/kiwifs/kiwifs/commit/474d9dc788ae707477d3de41280ac66ec13257ab))
* **ui:** stabilize force graph hover updates ([a07ad78](https://github.com/kiwifs/kiwifs/commit/a07ad78ca862fba8012abf5d4fd082126433b36a))

## [0.17.3](https://github.com/kiwifs/kiwifs/compare/v0.17.2...v0.17.3) (2026-05-17)


### Features

* **ui:** add kiwi-app, kiwi-diff, kiwi-kanban blocks and fix playground YAML export ([#86](https://github.com/kiwifs/kiwifs/issues/86)) ([cd7d545](https://github.com/kiwifs/kiwifs/commit/cd7d5453d685aef5f4b72991930410959f47b7f5))

## [0.17.2](https://github.com/kiwifs/kiwifs/compare/v0.17.1...v0.17.2) (2026-05-17)


### Features

* **ui:** add rich markdown widgets — chart, tabs, columns, color, progress, playground ([#85](https://github.com/kiwifs/kiwifs/issues/85)) ([9b9ac02](https://github.com/kiwifs/kiwifs/commit/9b9ac02df925f2a5daed2d9b4d26f73a45b7a04d))
* workflow API, kanban UI overhaul, and multi-space fix ([961887a](https://github.com/kiwifs/kiwifs/commit/961887a64648f22542dcacc53bb3dc1a4c147354))
* workflow API, kanban UI overhaul, and multi-space fix ([0f00b51](https://github.com/kiwifs/kiwifs/commit/0f00b51686f9a2df49a5e0c155293514c7cca69c))


### Bug Fixes

* **markdown:** preserve unicode heading slugs ([19dcd45](https://github.com/kiwifs/kiwifs/commit/19dcd45ae86facd2a02799b3114984a44f2d1110))
* **markdown:** preserve unicode heading slugs ([0d740a5](https://github.com/kiwifs/kiwifs/commit/0d740a5f4440365bb0ee6e2b09db199e8281ae9e))
* persist dynamically created spaces across restarts ([4d33354](https://github.com/kiwifs/kiwifs/commit/4d33354601251c943e6fb0ec8153abb48526e765))
* persist dynamically created spaces across restarts ([d9d741e](https://github.com/kiwifs/kiwifs/commit/d9d741e4eae02010bc4807060da7399b703d581e))
* **ui:** preserve frontmatter in WYSIWYG editor ([8c28cce](https://github.com/kiwifs/kiwifs/commit/8c28cce890da9c20cb06ebf42f0d0d53170d3950))
* **ui:** preserve frontmatter in WYSIWYG editor ([0400d78](https://github.com/kiwifs/kiwifs/commit/0400d786a513694850491c128e965f6c42dd8b6e))
* YAML frontmatter editor data corruption bugs ([572748b](https://github.com/kiwifs/kiwifs/commit/572748b6232d2ead8ecdab16082e7717131731db))

## [0.17.1](https://github.com/kiwifs/kiwifs/compare/v0.17.0...v0.17.1) (2026-05-15)


### Features

* **cli:** connect, login, and update commands ([12b181e](https://github.com/kiwifs/kiwifs/commit/12b181e5745ddfd9de6205a8737d2afc707a3811))
* create and manage kanban boards ([9754d25](https://github.com/kiwifs/kiwifs/commit/9754d259ac13a87823af8d103d829ffec6ce9288))
* **kanban:** create cards from board ([7d39595](https://github.com/kiwifs/kiwifs/commit/7d39595dccdcf38f8820ce0b9a57a119adc77f1e))
* **ui:** create kanban workflow boards ([2c534c4](https://github.com/kiwifs/kiwifs/commit/2c534c431263aa52351b2a6e1b75de0d300dec50))
* **ui:** delete kanban workflow boards ([6e719d0](https://github.com/kiwifs/kiwifs/commit/6e719d05de4d391c6a66d867cebd09bfbcad8fdc))
* **ui:** edit kanban workflow columns ([896db34](https://github.com/kiwifs/kiwifs/commit/896db3469e4180b61872c2a778383123953b7612))


### Bug Fixes

* resolve TS2339 in workflow board type ([54d0fce](https://github.com/kiwifs/kiwifs/commit/54d0fcefcc563dbd8cd04ec05fbd1a0a2bd5aa6e))
* **ui:** adapt getWorkflowBoard to workflow+board API shape ([bcef178](https://github.com/kiwifs/kiwifs/commit/bcef178dfccaf721016fba03d112adebc3eeab68))

## [0.17.0](https://github.com/kiwifs/kiwifs/compare/v0.16.0...v0.17.0) (2026-05-14)


### Features

* agent-driven canvas generation with Graphviz auto-layout ([4595b69](https://github.com/kiwifs/kiwifs/commit/4595b695fdd6bd18432629996b4c2fd756997884))

## [0.16.0](https://github.com/kiwifs/kiwifs/compare/v0.15.1...v0.16.0) (2026-05-14)


### Features

* **ui:** reveal current page in tree ([406cbb1](https://github.com/kiwifs/kiwifs/commit/406cbb1bfd5bbb05d8a841856ede5256c3698d29))
* **ui:** reveal current page in tree ([5af338b](https://github.com/kiwifs/kiwifs/commit/5af338b29462650a8504ab6bbfc83efe201f0223))


### Bug Fixes

* **ui:** add rAF cleanup, focus anchors in tree reveal ([124e91a](https://github.com/kiwifs/kiwifs/commit/124e91afa82eacfc85167d3b2901e3a2560a5855))

## [0.15.1](https://github.com/kiwifs/kiwifs/compare/v0.15.0...v0.15.1) (2026-05-13)


### Bug Fixes

* **ui:** parse hex, RGB, and HSL inputs in KiwiThemeEditor ([5da448d](https://github.com/kiwifs/kiwifs/commit/5da448d64139b7ccd6c2fafe3b3ed17285b00e67))

## [0.15.0](https://github.com/kiwifs/kiwifs/compare/v0.14.1...v0.15.0) (2026-05-13)


### Features

* rebase backup branch before push ([bb825ed](https://github.com/kiwifs/kiwifs/commit/bb825ed3309a9f68ec572e6d372393acee258433))
* rebase backup branch before push ([0564cc6](https://github.com/kiwifs/kiwifs/commit/0564cc6ed53bff104c21bd707a5422a8636fef53))
* **ui:** add Mermaid diagram zoom controls ([92b5b8a](https://github.com/kiwifs/kiwifs/commit/92b5b8af181a5de02c17c37f750f25bbecc7db23))
* **ui:** add Mermaid diagram zoom controls ([39badf1](https://github.com/kiwifs/kiwifs/commit/39badf1fcafd7feff11924521836780df95ca360))


### Bug Fixes

* **api:** avoid duplicate Atom XML declaration ([cf0dcbb](https://github.com/kiwifs/kiwifs/commit/cf0dcbb3e4eebbc76840b7910a1884bc6d97cdac))
* **api:** avoid duplicate Atom XML declaration ([dc3349a](https://github.com/kiwifs/kiwifs/commit/dc3349a979b7c042a5165ba33ded05a2da0f4158))

## [0.14.1](https://github.com/kiwifs/kiwifs/compare/v0.14.0...v0.14.1) (2026-05-13)


### Bug Fixes

* canvas routing collision + MCP parity for canvas/views/timeline ([#62](https://github.com/kiwifs/kiwifs/issues/62)) ([788b3a6](https://github.com/kiwifs/kiwifs/commit/788b3a6776200bc293f1b401bef2a1f142a0b3a3))

## [0.14.0](https://github.com/kiwifs/kiwifs/compare/v0.13.0...v0.14.0) (2026-05-12)


### Features

* knowledge features v2 — graph analytics, web clipper, bases, canvas, timeline, kanban ([#61](https://github.com/kiwifs/kiwifs/issues/61)) ([d958d64](https://github.com/kiwifs/kiwifs/commit/d958d649f8a8c58ea338c7d0a6b82e0c3fd76586))


### Bug Fixes

* **ui:** hide SpaceSelector when embedded in cloud shell ([15e7f11](https://github.com/kiwifs/kiwifs/commit/15e7f1195ec5172c1ab4067ac922ac383635cb5c))

## [0.13.0](https://github.com/kiwifs/kiwifs/compare/v0.12.0...v0.13.0) (2026-05-12)


### Features

* **ui:** extend theme hooks and kiwiTheme export; tighten release workflow ([e9ccc0a](https://github.com/kiwifs/kiwifs/commit/e9ccc0aecb932ae2b949a10078971f2308aa7f09))


### Bug Fixes

* **ui:** use double-cast for window-to-Record assertions ([#59](https://github.com/kiwifs/kiwifs/issues/59)) ([4b4b82b](https://github.com/kiwifs/kiwifs/commit/4b4b82b0432b4f51a6dc282f8a40e2573ce15b5c))

## [0.12.0](https://github.com/kiwifs/kiwifs/compare/v0.11.0...v0.12.0) (2026-05-12)


### Features

* **import:** connection browse API, KiwiImportWizard + KiwiData, handler wiring ([f0477ef](https://github.com/kiwifs/kiwifs/commit/f0477effd7dd8aedffcef8ec3ca08db2dd268385))


### Bug Fixes

* **ui:** cast credentials check to boolean for ReactNode compat ([#57](https://github.com/kiwifs/kiwifs/issues/57)) ([0474c41](https://github.com/kiwifs/kiwifs/commit/0474c41e7ee8677a1b261ade647ba9a3f340aa80))

## [0.10.0](https://github.com/kiwifs/kiwifs/compare/v0.9.0...v0.10.0) (2026-05-10)


### Features

* markdown auto-format on write + kiwi_lint MCP tool ([#53](https://github.com/kiwifs/kiwifs/issues/53)) ([ad76ac9](https://github.com/kiwifs/kiwifs/commit/ad76ac980c3e60cbb8b3bd0936b6d3d77fda9719))


### Bug Fixes

* **ui:** array frontmatter parsing; dedupe properties block; print layout ([6ad6dc3](https://github.com/kiwifs/kiwifs/commit/6ad6dc3f65dd22f0026fcb61af5e0a5771855f40))
* **ui:** batch fix theme editor, search, wiki links, graph, and nav bugs ([a3fe400](https://github.com/kiwifs/kiwifs/commit/a3fe400944df7cad6eaef800a415a570ae6fb1db))
* **ui:** batch fix theme editor, search, wiki links, graph, and nav bugs ([c6ad3dd](https://github.com/kiwifs/kiwifs/commit/c6ad3dd1548ea4d15b9d014716021114da1a83bf))
* **ui:** refine KiwiPage, ToC, page actions, and base styles ([096688f](https://github.com/kiwifs/kiwifs/commit/096688fc1f80ba549f0f81592a4d7cbf63c7dab3))
* **ui:** screen-reader title for command palette dialog ([cb9c6d0](https://github.com/kiwifs/kiwifs/commit/cb9c6d0649e45f38f7b36c9be015ba0373f5b1be))
* **ui:** shrink recent-search clear icon in KiwiSearch ([dd372fc](https://github.com/kiwifs/kiwifs/commit/dd372fc468613fe6c47f29afdfc8b140dfb1f21b))
* **ui:** tweak App shell, page actions, and global CSS ([5181591](https://github.com/kiwifs/kiwifs/commit/5181591868072a243ace8123a4a5a66697030a88))

## [0.9.0](https://github.com/kiwifs/kiwifs/compare/v0.8.0...v0.9.0) (2026-05-09)


### Features

* **ui:** comprehensive markdown rendering v2 ([2b6e79a](https://github.com/kiwifs/kiwifs/commit/2b6e79a3b7a5427ecd212c87db7ed343fb8e6645))
* **ui:** comprehensive markdown rendering v2 ([c78aeff](https://github.com/kiwifs/kiwifs/commit/c78aeffa0ccfa245d5c9b3ebef871f3691523637))
* **ui:** ship bundled themes wiki; wire App and useTheme hooks ([a68c47c](https://github.com/kiwifs/kiwifs/commit/a68c47cc0adb1b751b03d093a061941e03537f8b))

## [0.8.0](https://github.com/kiwifs/kiwifs/compare/v0.7.0...v0.8.0) (2026-05-09)


### Features

* **ui:** upgrade Tailwind CSS v3 → v4 ([8dacf29](https://github.com/kiwifs/kiwifs/commit/8dacf29e553759f4afab98d11ae24a924c381acb))


### Bug Fixes

* copy .npmrc in Dockerfile for legacy-peer-deps ([2e9b13b](https://github.com/kiwifs/kiwifs/commit/2e9b13b88327dc66d0cc79acde87487580bbbc87))
* **ui:** responsive layout + fix CI build ([74f500a](https://github.com/kiwifs/kiwifs/commit/74f500ac02de29074e65736107ffa59c324b37e5))

## [0.7.0](https://github.com/kiwifs/kiwifs/compare/v0.6.0...v0.7.0) (2026-05-08)


### Features

* draft spaces — git-backed agent staging with isolated worktrees ([83b046b](https://github.com/kiwifs/kiwifs/commit/83b046bbcc3083d8d8f6e5f1a92db7db296491c4))

## [0.6.0](https://github.com/kiwifs/kiwifs/compare/v0.5.1...v0.6.0) (2026-05-08)


### Features

* **ui:** add [[wiki-link autocomplete to source editor ([#44](https://github.com/kiwifs/kiwifs/issues/44)) ([f8a68f3](https://github.com/kiwifs/kiwifs/commit/f8a68f37082c20c6be450ce0eb31e39f0b3bdd76))
* **ui:** make Markdown source editing the default ([0c83832](https://github.com/kiwifs/kiwifs/commit/0c83832741d297513b4990984b90fc20469b9e2c))
* **ui:** make Markdown source editing the default ([c855fc5](https://github.com/kiwifs/kiwifs/commit/c855fc5c3a404a8c83a84e8bce0907b1871bd487))


### Bug Fixes

* allow agents to read/write .kiwi/rules.md and playbook.md ([#41](https://github.com/kiwifs/kiwifs/issues/41)) ([4b01988](https://github.com/kiwifs/kiwifs/commit/4b019889535cff99666e2caefeb091f96da7d6c5))
* **ui:** diversify graph community colors ([5506002](https://github.com/kiwifs/kiwifs/commit/5506002553f834a4c2b447cf8f5f77f5b452acf5))
* **ui:** improve graph label contrast ([6666806](https://github.com/kiwifs/kiwifs/commit/66668066ef750885d736d24a33686e087aea6fb3))
* **ui:** preserve graph colors while hovering ([0de79fa](https://github.com/kiwifs/kiwifs/commit/0de79fa5169569837e2ceb0ed09ebccb5bb97008))
* **ui:** render knowledge graph node borders ([f174c76](https://github.com/kiwifs/kiwifs/commit/f174c76e847ea52b0fe1e353dbc8d2111adf8c4e))
* **ui:** stabilize large knowledge graph rendering ([8309365](https://github.com/kiwifs/kiwifs/commit/830936571ea7c24462fe315d69728cad35710ba8))

## [0.5.0](https://github.com/kiwifs/kiwifs/compare/v0.4.1...v0.5.0) (2026-05-06)


### Features

* agent-ready infrastructure — claims, workflows, webhooks, _blocked ([722de40](https://github.com/kiwifs/kiwifs/commit/722de40c188cba401ada9dd6e933315b4410b89a))
* agent-ready infrastructure — claims, workflows, webhooks, _blocked ([6150d6e](https://github.com/kiwifs/kiwifs/commit/6150d6ecccd71a596c6867112d78af8aad6bc39d))
* ML & analytics features — 10 new capabilities ([6cefa7c](https://github.com/kiwifs/kiwifs/commit/6cefa7c804f0fb4795c36351fe14cc3f755c8547))
* ML & analytics features — 10 new capabilities ([275b25b](https://github.com/kiwifs/kiwifs/commit/275b25b888dc47300bf996b075dc381aa2dd5f92))
* protect HTTP MCP endpoint with API key auth ([#34](https://github.com/kiwifs/kiwifs/issues/34)) ([fdd6dac](https://github.com/kiwifs/kiwifs/commit/fdd6dac5f172bf8077ce1f350a8ee9b25b5a4114))
* render Mermaid diagrams in Markdown pages ([6300dae](https://github.com/kiwifs/kiwifs/commit/6300dae7818acadaebb72422d3856a0ce00da2ad))
* render Mermaid diagrams in Markdown pages ([9cbe657](https://github.com/kiwifs/kiwifs/commit/9cbe657d10517f321fb8fb0bb20db403faa322a6))
* template consolidation, kiwi_context, UI updates, doc fixes ([06585d8](https://github.com/kiwifs/kiwifs/commit/06585d89db748a8bb60ef56cccb022a8496f43af))
* template consolidation, kiwi_context, UI updates, doc fixes ([#36](https://github.com/kiwifs/kiwifs/issues/36)) ([e35d2a1](https://github.com/kiwifs/kiwifs/commit/e35d2a108ee0e8f539d33c7bae97e3886e065e6c))
* X-Kiwi-Space header dispatch + config-file spaces ([05b442d](https://github.com/kiwifs/kiwifs/commit/05b442de3556e6874be828bc0176ab446bbd7455))


### Bug Fixes

* extract MermaidDiagram, add dark mode reactivity and Storybook stories ([5313577](https://github.com/kiwifs/kiwifs/commit/53135775e3185b4087b0d592072d79dbbc5ef144))

## [0.4.1](https://github.com/kiwifs/kiwifs/compare/v0.4.0...v0.4.1) (2026-05-02)


### Bug Fixes

* sanitize yaml.v2 map types for JSON serialization in metadata_only ([fc5cb5a](https://github.com/kiwifs/kiwifs/commit/fc5cb5a3d143199bb9680ecded0bb8b0e3997cbf))

## [0.4.0](https://github.com/kiwifs/kiwifs/compare/v0.3.0...v0.4.0) (2026-05-02)


### Features

* add HTTP transport for MCP server ([#30](https://github.com/kiwifs/kiwifs/issues/30)) ([3ca2813](https://github.com/kiwifs/kiwifs/commit/3ca28132943dd39864f8cd206f903e766021b750))
* agent infrastructure primitives ([#31](https://github.com/kiwifs/kiwifs/issues/31)) ([0127d65](https://github.com/kiwifs/kiwifs/commit/0127d652d422322e4a597a3746d927b0ac0f9512))
* **ui:** add copy code button, skeletons, error boundaries, and UX improvements ([#27](https://github.com/kiwifs/kiwifs/issues/27)) ([57ea6a8](https://github.com/kiwifs/kiwifs/commit/57ea6a8587bceb4287287baab1190ddc39974090))


### Bug Fixes

* add items schema for bulk write files ([#28](https://github.com/kiwifs/kiwifs/issues/28)) ([757c241](https://github.com/kiwifs/kiwifs/commit/757c24139ca5c0b7e90502d410d18b585873a531))

## [0.3.0](https://github.com/kiwifs/kiwifs/compare/v0.2.0...v0.3.0) (2026-05-01)


### Features

* **ui:** add CSS rendering features and enrich Storybook stories ([#26](https://github.com/kiwifs/kiwifs/issues/26)) ([397a2b5](https://github.com/kiwifs/kiwifs/commit/397a2b58396e781d92583f5c0eeaaa6852879544))
* **ui:** add Storybook with stories for all components ([#25](https://github.com/kiwifs/kiwifs/issues/25)) ([9d2be25](https://github.com/kiwifs/kiwifs/commit/9d2be25066aa99c8333d2f3c32fb7b0dfff58796))
* **ui:** render and edit Excalidraw markdown drawings ([ff3120c](https://github.com/kiwifs/kiwifs/commit/ff3120ca5797a560a847be6d7dad960f61237bcc))
* **ui:** render and edit Excalidraw markdown drawings ([9e36dbe](https://github.com/kiwifs/kiwifs/commit/9e36dbed0fed44bd0a4650f636d72552d9c97764))


### Bug Fixes

* **ui:** fix story rendering and add dark mode toggle ([e324a5c](https://github.com/kiwifs/kiwifs/commit/e324a5cdcb2a0d7c22a64ba1037c3c76394e1460))
