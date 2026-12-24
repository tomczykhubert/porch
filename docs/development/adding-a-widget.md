# Adding a widget

A widget is a config struct and one Go file, tested against recorded answers of the app. The rules
every widget follows, and what a recipe can read, are in
[`decisions/widgets.md`](decisions/widgets.md).

Choose its kind, then copy the model of that kind: search the repository for the model's type
name and add the new type beside each place it appears.

- A **recipe**, if every figure is a number at a fixed place in the JSON answer to a GET request,
  or the count of a list there that the app does not page. Model: `seerr`.
- **Handwritten** Go for anything else: a sum or a ratio, a list searched or filtered, a label from
  the data, a request that depends on another's answer. Models: `immich`, and `jellyfin` for one
  with a menu of figures.

The tests that run over every widget type fail until the new one is in their lists, and name what
is missing: its case in the decoder (`Widget.unmarshalNode`), in `Widget.TLS`, `Widget.Audiences`
and `Widget.Address`, its required keys, a menu's names and labels, and the markers of its page.
No test names these three:

- the type's case in `New` (`internal/widgets/widgets.go`): without it the tile shows as a plain
  tile;
- its case in `Widget.Secrets` (`internal/config/widgets.go`): without it the widget fetches with
  no credentials;
- the labels of a handwritten widget without a menu, when no locale file has them: the tile shows
  the label's key.

The steps below are what the tests do not check either.

1. **Config.** Add the struct to `internal/config/widgets.go` and to `widgetConfigs`. Write its
   `doc` and `example` tags for a deployer: they become the key table of the widget's page. The
   `doc` tag of `fields` says what each name counts, when it warns and the app version it needs.
   An API key's or setting's menu path is the one the app's current version shows. Name a version
   only for the minimum supported one or for a change in behaviour. A
   widget that shows one person's own data with that person's key is `personal` and has no
   `Audiences` ([Personal widgets](../widgets/README.md#personal-widgets)). A key that changes what
   the widget fetches or shows joins `Widget.KeyOptions`.
2. **Fetching.** Write `internal/widgets/<type>.go` as the model does. Ask the app only through
   the helpers of `request.go`, with the path a constant and the credentials in a header, never in
   the path or the query. In a handwritten widget, decode into pointer fields, so a missing field
   is an error and not a zero shown as true.
3. **Recorded answers.** Record real responses of the app into
   `internal/widgets/testdata/<type>/` and anonymise them before committing: no deployment's
   names, hosts, users or clients ([examples](decisions/examples.md)). Where a recording is mostly
   names, write the answers by hand in the full shape of a real one. Test `Fetch` against them and
   against the app's own errors: a wrong key, a missing permission, an answer without the fields. A
   recipe's test also needs an answer where every figure is 0 and one where every threshold is
   passed.
   The version the answers come from goes in the Notes of the widget's page, in a line like "The
   widget is tested against the answers of Immich 4.0.1." Whoever records new answers updates that
   line in the same PR.
4. **Words.** Add the labels to every locale file in `internal/i18n/locales/`: short nouns, read as
   column headers. In a label with `{n}`, a no-break space (U+00A0) joins the number to its unit.
5. **Width.** A widget that brings a longer figure (a new unit, a count with a large total) adds it
   to the longest figures in `web/e2e/widgets.spec.ts`, which checks that each fits its column.
6. **The page.** Add `docs/widgets/<type>.md`, shaped like the other pages: what the widget shows,
   how to create its credentials with the least permissions, the keys, an example, and the notes a
   deployer needs. Under "Keys", put the type's two markers, copied from another page with the
   type name changed; `make generate` writes the table between them. Link the page from
   [`docs/widgets/README.md`](../widgets/README.md).
   Add the type to the dropdown of the form for a broken widget,
   `.github/ISSUE_TEMPLATE/widget-broken.yml`.
7. **The sample.** So that `make dev` shows the widget, add routes for it to `tools/fakeapps`,
   answering from the recorded responses, and a tile to `examples/porch.yaml`. Copy the tile's logo
   unchanged from dashboard-icons, with a row in `examples/icons/NOTICE.md`.
8. **The app's API spec.** Add the type to `specs` in `tools/fakeapps/published_test.go`, with the
   address of the app's OpenAPI file, or to `noSpec` when it publishes none. `make check-apis`
   finds what the widget reads through its sample and compares it with the spec, as a workflow does
   every week.

A menu's names are public from the release that first offers them: a name is never removed or
renamed without an alias that keeps the old one working, with a warning in the log, for at least
one release.
