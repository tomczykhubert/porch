# Decisions

Why Porch works the way it does: each file states a problem, the rules chosen, what was rejected
and what is easy to break. What Porch is for is in [`scope.md`](../../scope.md), and where the code
is in [`architecture.md`](../architecture.md).

**What belongs here.** A sentence stays only if, without it, a reader would make a mistake that CI
won't catch, and the fact can't be seen on the page, in the config reference, or in the file it is
about. Each fact has one home, and other places link to it.

- [`session-and-instant-load.md`](session-and-instant-load.md)
- [`configuration.md`](configuration.md)
- [`auth-and-audiences.md`](auth-and-audiences.md)
- [`search.md`](search.md)
- [`widgets.md`](widgets.md): the rules for every widget.
- [`widget-apps.md`](widget-apps.md): what was chosen and rejected for each app.
- [`notifications.md`](notifications.md): the messages from ntfy.
- [`ui.md`](ui.md): themes and the background, the grid, apps off the page, the page's policy, the
  look, the top bar, notifications, widget tiles, tile status, icons and fonts.
- [`examples.md`](examples.md): the sample config, logos, screenshots and proxy examples.
- [`testing.md`](testing.md): end-to-end tests, the speed measurement and the check of the apps' APIs.
