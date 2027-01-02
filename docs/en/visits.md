# Visits of a site

VirtualFleet counts the visits of an entrypoint: the pages seen, the visitors, where they come from and what they go through. Nothing is added to the pages of the site, and no IP address is kept or sent elsewhere. It is off until you ask for it.

## Count the visits

In the web interface, open an entrypoint, then the tab "Visits" and "Count the visits". Or:

```sh
sudo vfctl set entrypoint web-in visits=on     # off stops, and keeps what is already counted
vfctl visits web-in                            # the last 30 days
vfctl visits web-in --period 12mo              # or 7d, 90d, all
vfctl visits web-in --visitor 5f1d6c2a9b3e4870 # what a visitor went through
sudo vfctl delete visits web-in                # erase everything
```

The page shows the visitors, the visits and the pages seen, of the day and of the period, a chart by day, the pages with a search, the countries, the cities, the Internet providers, the latest visitors with what they went through, and the last 50 pages seen.

- **A visitor** is an IP address. The people of a household therefore often count as one, and somebody who goes from Wi-Fi to the mobile network counts as new. In IPv6, the network of the household (`/64`) is what counts.
- **A visit** ends after 30 minutes without a page. The number of visits tells whether a visitor came back.
- **A page seen** is a page that somebody opened. The same page loaded again within 10 seconds does not count twice.
- **Counted apart**: the robots that say so, the errors, and the files that the pages load. A robot that passes for a browser counts as a visitor, up to 60 pages a minute.
- **In TCP and in UDP**, there are no pages: VirtualFleet counts the visitors, their visits, where they come from and the volume exchanged.

Counting waits for nothing and does not slow the site down: measured on a Mac, it adds about 3 millionths of a second to a page. When the node is overloaded, visits are lost, never requests.

## Leave some visits out

```sh
sudo vfctl set entrypoint web-in uncounted=203.0.113.7,2001:db8:1:2::/64   # your office; none to count everybody
```

When your address changes, rather open `/.virtualfleet/visits` on your site, in each browser: a button there stops counting this browser for a year. Your visitors can do the same.

## A site that changes page without loading again

Some sites, such as those made with React or Vue, only call the server for the first page. To count the next ones, paste this line in the site:

```html
<script src="/.virtualfleet/visits.js" defer></script>
```

It is optional. This small file comes from your entrypoint, writes nothing in the browser, and only sends the address of the page, without what follows `?`. If the site has a content security policy (CSP), it has to accept `'self'` for `script-src` and `connect-src`.

## The country, the city and the provider

As soon as an entrypoint counts its visits, the node downloads each month the free base of [DB-IP](https://db-ip.com), about 65 MB, which takes 130 on the disk. The addresses are looked up in this copy: none goes to an outside service. The places are approximate, above all the city.

```sh
sudo vfctl settings visits-places=off          # no download, no country; the base is erased
```

The licence of this base asks for a link to DB-IP wherever its results are shown: it is already in the interface. Add it if you publish them elsewhere.

## Behind Cloudflare, or another relay

A relay receives the visitors instead of your node: unless told otherwise, they all seem to have its address. Name the one that you trust:

```sh
sudo vfctl set entrypoint web-in relays=cloudflare      # its networks are known
sudo vfctl set entrypoint web-in relays=192.0.2.10      # the address of your own relay; none for none
```

The address that it gives in `X-Forwarded-For` then becomes the one of the visitor, for the visits, for `allow=`, for the tries of the password, for `visitor-limit=` and for the app. The same header sent by anybody else is ignored.

- Only name machines that you trust: a relay can give any address, so also one that `allow=` lets in.
- With `relays=cloudflare`, another customer of Cloudflare can send requests through the same networks. Do not count on `allow=` alone to protect a site behind it.
- This only holds in HTTP and in HTTPS.

## What is kept

| Kept | Never kept |
| --- | --- |
| A fingerprint of the IP address, different for each entrypoint | The IP address |
| The address of the page, without what follows `?` | What follows `?`, and the long codes in the address |
| The date and the time | The browser, the device, the page that led there |
| The country, the city and the Internet provider | A cookie, except for those who refuse to be counted |

The visits are kept for 13 months, and take 500 MB at most: beyond that, the oldest days of every entrypoint are erased.

```sh
sudo vfctl settings visits-history=6mo visits-limit=1G   # 25 months at most
```

They are in `/var/lib/virtualfleet/visits.db`, which the backups of VirtualFleet do not take. Deleting an entrypoint erases its visits too.

## Tell the visitors

A fingerprint is still personal data: VirtualFleet uses it to recognize somebody who comes back. Your visitors must know it, and be able to refuse. Here is a text to adapt, for the page "Privacy" of your site:

> This site measures its audience to know which pages are useful. For each page that you open, it records its address, the date and the time, and the city and the Internet provider guessed from your IP address. The IP address itself is not kept: a fingerprint replaces it, which only exists on this site. This information is kept for 13 months on our server and is given to nobody. No cookie is used for it. To stop being counted, open the page `/.virtualfleet/visits`.

This page exists on each entrypoint that counts its visits, in French and in English. This text is a help, not legal advice: what the law asks depends on your site and your country.
