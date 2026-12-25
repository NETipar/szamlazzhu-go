# A kapcsolat

A kliens a keretrendszer [HTTP-kliensén](https://laravel.com/go/docs/http-client) keresztül beszél a szamlazz.hu-val. Ez az útmutató arról szól, hogyan megy el egy kérés, mit küld a kliens a kérésen felül, és mit ír a naplóba.

## Időkorlátok

A `SZAMLAZZHU_TIMEOUT` azt adja meg, hány másodpercig vár a kliens a válaszra; az alapérték `30`, a `0` pedig korlátlan várakozást jelent. A `SZAMLAZZHU_CONNECT_TIMEOUT` azt, hogy hány másodpercig vár a kapcsolat felépülésére; a `0`, az alapérték, a HTTP-kliens saját korlátját hagyja érvényben.

Az időtúllépésre futó kérés `*ConnectionError` hibával áll meg. A szamlazz.hu ettől még megkaphatta: lásd [Kérés, amely talán megérkezett](valaszok-es-hibak.md#kérés-amely-talán-megérkezett).

A kliens soha nem ismétel meg egy kérést, akkor sem, ha az alkalmazásod HTTP-kliense újrapróbálkozásra van beállítva. A megismételt kérés egy második bizonylatot hozhatna létre. Átirányítást sem követ, mert azzal az API-kulcsot tartalmazó kérés egy másik címre menne: az átirányító válasz `ErrInvalidResponse` vagy `ErrEmptyResponse` hibát ad. A `SZAMLAZZHU_API_URL` ezért a végpont pontos címe legyen.

## A kérés kontextusa

A kérés véget ér, ha véget ér a kontextus, amelyet átadsz neki. Egy handlerben ez a látogató kérése: ha a látogató elhagyja az oldalt, miközben a szamlazz.hu a számlát készíti, a számla úgy is létrejöhet, hogy az alkalmazásod nem tudja meg a számát.

A bizonylatokat egy queue-ban futó [job](https://laravel.com/go/docs/queues) állítsa ki, mert annak a kontextusa nem függ a látogatótól. A job kontextusa a job `Timeout` beállításával ér véget, amely alapértelmezés szerint 60 másodperc, ezért legyen hosszabb, mint a `SZAMLAZZHU_TIMEOUT`.

Ha handlerben állítasz ki bizonylatot, válaszd le a kontextust a látogatóról. A kérést a kliens saját időkorlátja ekkor is behatárolja:

```go
func Store(r *web.Request) *web.Response {
	ctx := context.WithoutCancel(r)

	created, err := szamlazzhu.From(ctx).GenerateInvoice(ctx, szamlazzhu.Invoice{
		OrderNumber: "ORDER-1",
		// ...
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(created.Number)
}
```

Ha a válasz már megérkezett, a kontextus nem számít tovább: a kliens akkor is eltárolja a PDF-et és megőrzi a munkamenetet, ha a kontextus közben véget ért.

## A munkamenet

A szamlazz.hu a kérésre munkamenet-sütivel válaszol, és az a kérés, amely visszaküldi a sütit, nem jelentkezik be újra. A kliens a munkamenet-azonosítót egy órán át az alkalmazás [cache-ében](https://laravel.com/go/docs/cache) tartja, olyan kulcs alatt, amely az API-kulcs SHA-256 hash-ét tartalmazza, magát a kulcsot soha.

- `SZAMLAZZHU_SESSION_DRIVER`: `cache`, vagy `none`, ha minden kérés új munkamenetet kezdjen.
- `SZAMLAZZHU_SESSION_CACHE_STORE`: a munkamenet-azonosítót őrző cache store. Nélküle az alapértelmezett store őrzi.
- `SessionCachePrefix`, `SessionTTL`: a cache-kulcs előtagja és a munkamenet-azonosító élettartama; [kódból](konfiguracio.md#beállítások-felülírása-kódból) állíthatók.

A cache hibája soha nem buktat el egy kérést. Ha a munkamenet-azonosítót nem lehet kiolvasni, a kliens figyelmeztetést naplóz, és a kérés új munkamenetet kezd. Ha nem lehet eltenni, a kliens figyelmeztetést naplóz, és a következő kérés kezd újat.

## Egyedi fejlécek

A `WithHeader` a kliens egy másolatát adja vissza, amely minden kéréssel elküld egy saját fejlécet. Az alkalmazásod közös kliense változatlan marad:

```go
partner := szamlazzhu.From(ctx).
	WithHeader("X-Partner", "acme").
	WithHeader("X-Request-Id", "42")

created, err := partner.GenerateInvoice(ctx, szamlazzhu.Invoice{})
```

A fejléc felülírja az azonos nevűt, azokat is, amelyeket a kliens magától küld (`charset`, `API`, `User-Agent`). Az olyan név vagy érték, amelyet a HTTP nem tud hordozni, a másolat minden kérését `*ConnectionError` hibával buktatja el. A kiírt vagy naplózott kliens a fejlécek nevét mutatja, az értéküket nem.

Ha az alkalmazásod minden kérésével szeretnél elküldeni egy fejlécet, állítsd be a `Headers` mezőt a `szamlazzhu.New`-nak átadott függvényben:

```go
szamlazzhu.New(func(cfg *szamlazzhu.Config) {
	cfg.Headers = map[string]string{"X-Partner": "acme"}
})
```

## Saját tanúsítványfájl

A `SZAMLAZZHU_CERT_PATH` egy hitelesítésszolgáltatókat tartalmazó PEM-fájlt nevez meg. A relatív útvonal az alkalmazásod alapkönyvtárához képest értendő:

```ini
SZAMLAZZHU_CERT_PATH=/etc/ssl/szamlazzhu/cacert.pem
```

A kliens ekkor a szamlazz.hu-hoz kapcsolódva csak a fájl hitelesítésszolgáltatóiban bízik meg, a rendszeréi helyett. A fájlt egyszer olvassa be, az alkalmazás indulásakor.

Ha a fájl nem olvasható, vagy nincs benne tanúsítvány, az alkalmazás nem indul el. A hiba egy `*CertificateError`, amely a fájl útvonalát is tartalmazza.

## Naplózás

A kliens az alkalmazásod [naplójába](https://laravel.com/go/docs/logging) ír:

| Szint | Mit naplóz |
| --- | --- |
| `debug` | Minden kérést, az űrlapmezője nevével és a csatolmányai számával. |
| `debug` | Minden mentett fájlt, az útvonalával. |
| `warning` | Azt a számlát, amelyet a szamlazz.hu elkészített, de nem tudott e-mailben elküldeni a vevőnek, a számával. |
| `warning` | Azt a munkamenet-azonosítót, amelyet nem lehetett a cache-ből kiolvasni vagy oda eltenni, az okával. |
| `error` | Azt a fájlt, amelyet nem lehetett eltárolni, az útvonalával. |

Az API-kulcs, a munkamenet-azonosító, a kérésdokumentumok és a válaszok soha nem kerülnek a naplóba.

A `debug` sorok az alapértelmezett `info` szinten nem látszanak. Ha látni szeretnéd őket, emeld meg a csomag szintjét:

```ini
LOG_LEVEL=info,szamlazzhu-go=debug
```

A HTTP-kliens is naplóz minden kimenő kérést `debug` szinten, az állapotkódjával és az időtartamával. Ezeket a sorokat a `httpclient=debug` mutatja meg, az alkalmazásod minden kérésére.
