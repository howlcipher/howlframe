# Scheme-scoped fetch grants

HowlNotes' browser host previously granted a page's host and effective port.
Its README records the remaining authority gap: the same host and port could
also be reached over the other HTTP scheme. Its 0.4.0 support change is the
origin of this requirement.

Decision: extend the existing fetch-grant grammar with an optional HTTP or
HTTPS scheme. This retains legacy host-only grants and allows applications
to choose exact origin authority. Strict raw authority parsing avoids paths,
userinfo and URL parser normalization of malformed grants. The alternative
of making every host grant scheme-bound would break existing callers; a
separate capability type would duplicate parsing and policy.

The shared capability parser and client, generated Go and generated Node and
browser JavaScript enforce the scope. The client checks initial requests as
well as redirects. Existing DNS, private destination, downgrade, port and
host matching rules remain applicable. Browser execution retains its existing
DNS limitations. Matched receipt grants retain the canonical scheme, and
scoped denial evidence suggests the exact attempted origin without URL
paths or secrets. Legacy-only diagnostics and static profiles remain
compatible.

HowlNotes can adopt this grammar after a compatible HowlFrame release.
