# SniShaper Privacy Policy

**Last updated:** 2026-12-16  
**Effective:** 2026-12-16  
**Applies to:** SniShaper desktop application (Windows), headless CLI, and Android client, published by SnishaperTeam.

SniShaper is a local network proxy tool. This policy explains what information the software handles, what is stored on your device, what leaves your device, and the controls you have. It is written to satisfy Windows Package Manager repository policy 1.5.1 and to describe the product's actual data practices.

## 1. Information the product processes

### 1.1 Network traffic and domain data

SniShaper operates a local HTTP/SOCKS5 proxy and, when you enable it, a TUN virtual network interface. To route connections, apply per-site rules, and perform optional TLS/ECH handling, the software reads the following from traffic passing through it:

- Destination hostnames (SNI / domain names), IP addresses, ports, and connection metadata.
- Request URLs and HTTP headers for connections that are subject to MITM-based rule processing.
- DNS queries when DNS hijacking is enabled.
- Traffic volume and connection state used for routing and the traffic statistics shown in the UI.

This processing happens locally, on the machine running SniShaper. SniShaper does not build advertising profiles and does not sell connection metadata. Encrypted payload contents are relayed without being inspected except where MITM-based features are explicitly enabled and the corresponding certificate has been installed.

### 1.2 Configuration, rules, and settings

The product stores user-editable settings in a per-user configuration directory (`config/settings.json` and related files), including listening ports, TUN options, routing mode, Cloudflare IP preferences, language, and theme. Per-site grouping rules and the site rule database are stored locally in `rules/config.json`. Subscription configurations (URLs, node lists, and usage counters) are stored locally when you add a subscription.

### 1.3 Logs and diagnostics

Runtime events, errors, and proxy activity are written to local log files and an in-memory log buffer displayed in the application's Logs page. A diagnostics export function can create a ZIP archive of local configuration and logs; before export, the application shows a preview and masks credential-bearing fields (API keys, tokens, secrets, passwords, Authorization headers, and URL credentials) with `[REDACTED]`. Logs and diagnostics stay on your device unless you choose to share the exported archive.

### 1.4 Certificates and private keys

When MITM-based features are used, SniShaper generates a local certificate authority (CA) certificate and private key and stores them in the per-user configuration directory. The CA private key is generated locally and is never transmitted to SnishaperTeam or to any third party. You can export, regenerate, install, or uninstall the CA certificate from the application's certificate controls.

### 1.5 API keys and credentials

Some optional features accept credentials, for example the `api_key` field for automatic Cloudflare IP-pool updates and credentials embedded in user-supplied DoH or subscription URLs. These values are stored locally in the per-user configuration directory. The diagnostics export masks them. Credentials are sent only to the endpoint you configure for that feature.

## 2. Where information is transmitted

SniShaper sends data only for the functions listed below, and generally only when the corresponding feature is enabled or you trigger the action:

- **Your configured proxy destinations:** traffic you route through the local proxy or TUN is forwarded to the destination servers you request.
- **DNS resolvers:** when DNS-over-HTTPS is configured, DNS queries are sent to the resolver URL you select (for example a Cloudflare DoH endpoint).
- **Server-mode relay and subscriptions:** if you enable server relay or add a subscription, connection data and subscription requests are sent to the relay or subscription endpoint you configured.
- **Software updates and announcements:** the updater queries GitHub Releases and may use mirror or proxy endpoints configured by the project to download release assets; the application fetches announcement metadata from the project's notice endpoints. These requests contain no browsing history, domain lists, or credentials.
- **Cloudflare IP pool updates:** only when enabled, the product fetches IP pool data from the URL you configure.

SnishaperTeam does not operate a central collection service for user traffic, domain histories, logs, certificates, private keys, or API keys.

## 3. Retention and deletion

- Logs are retained locally in log files and the in-memory buffer until rotated, cleared from the application, or the installation is removed.
- Settings, rules, subscriptions, certificates, and keys are retained locally until you change or remove them.
- Uninstalling the application does not automatically delete the per-user configuration directory. To remove all locally stored data, delete the SniShaper configuration directory in your user profile after uninstalling.

Because the product does not upload personal information to SnishaperTeam, there is no server-side retention period for such data.

## 4. Sharing

SniShaper does not sell personal information. Information is disclosed only as follows:

- To remote endpoints you explicitly configure (proxy destinations, DoH resolvers, relay or subscription servers, IP-pool update URLs).
- To project-controlled update and announcement endpoints for the limited purposes described in Section 2.
- When you voluntarily share a diagnostics export or a support bundle with a third party of your choosing.

## 5. Your controls

You can control data handling at any time:

- Enable or disable the system proxy, TUN mode, and DNS hijacking.
- Edit per-site routing rules and choose which connections are subject to MITM-based processing.
- Add, remove, or disable subscriptions and server relays; change or remove configured DoH resolvers.
- Enable or disable automatic Cloudflare IP-pool updates and remove any stored API key.
- View or clear logs, and review the diagnostics export preview before sharing it.
- Export, regenerate, install, or uninstall the local CA certificate and its key.
- Stop the proxy, quit the application, or uninstall it; then delete the per-user configuration directory to remove all locally stored data.

## 6. Security

Credentials are masked in diagnostics exports, and configuration and certificates are kept in the per-user configuration directory. Network features use encrypted transports where the underlying protocol provides them (HTTPS for update, announcement, and DoH requests; TLS for proxied connections where applicable). Keep your CA private key and diagnostics exports private.

## 7. Children

SniShaper is a general-purpose network tool and is not directed at children under 13. It does not knowingly collect personal information from children.

## 8. Changes to this policy

Updates to this policy will be published at this same URL with a revised "Last updated" date. Material changes will be called out in the release notes.

## 9. Contact

Questions about this policy or about data handling in SniShaper can be sent to [SniShaper@proton.me](mailto:SniShaper@proton.me).
