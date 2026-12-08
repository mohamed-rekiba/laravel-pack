# Sign-in with OAuth

An app in the no-port mode has no address that a browser can reach. So an OAuth provider can't send the end user back to the app by a plain web redirect. Pick one of three ways, by what the provider accepts:

| The provider accepts | Use |
|---|---|
| A redirect to a custom URL scheme | [A deep link with PKCE](#a-deep-link-with-pkce) |
| No redirect at all, with a code that the end user types | [The device flow](#the-device-flow), such as GitHub's |
| A redirect to `http://127.0.0.1:<port>`, such as Google and Microsoft Entra for a desktop app | [A loopback sign-in](#a-loopback-sign-in) |

Each way uses PKCE when the provider supports it: a desktop app can't keep a client secret, because any end user can read it out of the binary. Register the app with the provider as a public client, or as a desktop app. Microsoft Entra says that a public client must not use a secret. Google makes a client secret for a desktop app, but says that a desktop app can't keep it secret, and marks it optional in the token exchange.

Each way ends the same: the window loads the app's own callback route, with the session cookie of the window. So the callback checks `state` and the PKCE verifier from the session, as a web app does.

The sign-in page of the provider opens in the end user's browser. This needs `window.externalLinks` to be `"browser"`, the default. Many providers refuse to sign in inside an embedded webview.

## A deep link with PKCE

1. Set `deepLink.scheme` in the config, such as `notes`. See [the configuration](configuration.md). The OS registers the scheme when the end user installs the app.
2. Register the redirect URI `notes://auth/callback` with the provider.
3. The app's sign-in route makes `state` and a PKCE verifier, keeps both in the session, and redirects to the provider's authorize URL with `redirect_uri=notes://auth/callback`. The bridge opens that URL in the browser.
4. The provider redirects the browser to `notes://auth/callback?code=…&state=…`. The OS gives the URL to the app, and the window loads `/auth/callback?code=…&state=…`.
5. The callback route checks `state`, and swaps the code and the verifier for a token, from the server side of the app.

The window loads a deep link once, even when the OS sends it twice: a code works once.

A deep link works on any platform that registers the scheme. See [the protocol of the window](window-protocol.md#deep-links) for where each platform registers it.

## The device flow

The device flow needs no redirect, so it needs no deep link and no loopback. GitHub supports it for an OAuth app or a GitHub App once you turn on "Device Flow" in the app's settings.

1. The app posts its client ID to the provider's device code URL, such as `https://github.com/login/device/code`. The answer has a `device_code`, a `user_code`, a `verification_uri`, and an `interval`.
2. The app shows the `user_code` and a link to the `verification_uri`. The link opens in the browser, where the end user types the code.
3. The app polls the token URL, such as `https://github.com/login/oauth/access_token`, with the `device_code` and `grant_type=urn:ietf:params:oauth:grant-type:device_code`, no more often than `interval`. The answer is `authorization_pending` until the end user is done, then the token. A `slow_down` answer adds 5 seconds to the interval.

Poll from the server side of the app, such as from a queued job, and push the result to the page through a channel, or let the page poll a route of the app.

## A loopback sign-in

Google accepts, for a desktop app, a redirect to a loopback address, and not to a custom URL scheme. Microsoft Entra accepts one too. `pack.Loopback` opens such an address, on a free port, for one sign-in:

```go
redirect, err := pack.Loopback("/auth/google/callback")
// redirect is such as http://127.0.0.1:53124/auth/google/callback
```

1. Register the redirect URI with the provider, as the redirect URI of a desktop app:
   - Microsoft Entra ignores the port of a `localhost` redirect URI. Its docs do not say the same of `127.0.0.1`, which `pack.Loopback` gives, but they recommend `127.0.0.1`. Register `http://127.0.0.1/auth/entra/callback`, and test the sign-in with your app before you ship it. The Azure portal does not take an `http` URI of `127.0.0.1`: add it to `replyUrlsWithType` in the app's manifest.
   - Google's docs say that the redirect URI must match a registered one exactly, and do not say that Google ignores the port. Test the sign-in with your client before you ship it.
2. The app's sign-in route calls `pack.Loopback` with the path of its callback route. It makes `state` and a PKCE verifier, keeps them and the redirect URI in the session, and redirects to the provider's authorize URL with `redirect_uri` set to the redirect URI.
3. The provider redirects the browser to the loopback address. The address takes this one `GET`. It tells the browser that the end user can close the tab, loads `/auth/google/callback?code=…&state=…` in the window, and closes.
4. The callback route checks `state`, and swaps the code for a token with the same redirect URI.

The loopback address:

- listens on `127.0.0.1` only, so no other computer reaches it;
- takes only a `GET` of the path, with the `Host` of the address, so a site whose DNS name points at `127.0.0.1` can't use it;
- takes one redirect, then closes, and closes when no redirect comes in 10 minutes.

`pack.Loopback` returns `pack.ErrNoWindow` in an app that shows no window with no port: in embed mode, in port mode, or in a console command.

The app has no port, but this sign-in opens one for a few minutes. Any program on the computer can reach it while it is open. That is the same reach that the provider's loopback rule gives any desktop app. The `state` check stops a code that the app did not ask for.
