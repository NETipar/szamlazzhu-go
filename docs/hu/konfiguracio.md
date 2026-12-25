# Konfiguráció

A csomag az alkalmazás indulásakor a környezetből olvassa fel a beállításait. Nincs publikálandó konfigurációs fájl: egy beállítást abban a függvényben írsz felül, amelyet az alkalmazásod a `szamlazzhu.New`-nak ad át.

## A csomag felvétele

```go
package bootstrap

import (
	"github.com/netipar/szamlazzhu-go"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{szamlazzhu.New()},
		// ...
	}
}
```

A csomag az alkalmazásod service-eként regisztrálja a kliensét. A `szamlazzhu.From` a kérésből adja vissza a klienst, vagy abból a kontextusból, amelyet egy job, egy parancs vagy egy listener kap. A függvény pánikol, ha az alkalmazás nem sorolja fel a csomagot.

## Környezeti változók

A változónevek megegyeznek a PHP-csomagéval, így a meglévő `.env` tovább működik.

```ini
SZAMLAZZHU_API_KEY=your-agent-key
SZAMLAZZHU_DOWNLOAD_PDF=true
SZAMLAZZHU_SAVE_PDF=true
SZAMLAZZHU_TIMEOUT=30
SZAMLAZZHU_SESSION_DRIVER=cache
```

| Változó | Mit állít be | Alapérték |
| --- | --- | --- |
| `SZAMLAZZHU_API_KEY` | A szamlazz.hu-fiókod Számla Agent kulcsa. | üres |
| `SZAMLAZZHU_API_URL` | A Számla Agent végpontjának címe. | `https://www.szamlazz.hu/szamla/` |
| `SZAMLAZZHU_DOWNLOAD_PDF` | Elküldi-e a szamlazz.hu az elkészült bizonylat PDF-jét. | `true` |
| `SZAMLAZZHU_RESPONSE_TYPE` | A számlakérésre adott válasz formája: `1` szöveges, `2` XML. | `1` |
| `SZAMLAZZHU_TIMEOUT` | Hány másodpercig vár a kliens a válaszra. A `0` korlátlan várakozást jelent. | `30` |
| `SZAMLAZZHU_CONNECT_TIMEOUT` | Hány másodpercig vár a kapcsolat felépülésére. A `0` a HTTP-kliens saját korlátját hagyja érvényben. | `0` |
| `SZAMLAZZHU_AGGREGATOR` | Az aggregátor neve, amelyen át a kérések érkeznek. | üres |
| `SZAMLAZZHU_SAVE_PDF` | [Eltárolja-e](mentett-fajlok.md) a kliens a szamlazz.hu-tól kapott PDF-et. | `true` |
| `SZAMLAZZHU_SAVE_RESPONSE_XML` | Eltárolja-e a kliens a Számla Agent minden válaszát. | `false` |
| `SZAMLAZZHU_STORAGE_DISK` | A mentett fájlok tárolólemeze. | az alapértelmezett lemez |
| `SZAMLAZZHU_SESSION_DRIVER` | Hol él a [munkamenet-azonosító](kapcsolat.md#a-munkamenet): `cache` vagy `none`. | `cache` |
| `SZAMLAZZHU_SESSION_CACHE_STORE` | A munkamenet-azonosítót őrző cache store. | az alapértelmezett store |
| `SZAMLAZZHU_CERT_PATH` | PEM-fájl azokkal a [hitelesítésszolgáltatókkal](kapcsolat.md#saját-tanúsítványfájl), amelyekben a kliens megbízik. | nincs |

### Hibás beállítások

Az olyan érték, amelyet a csomag nem tud értelmezni, például a `SZAMLAZZHU_RESPONSE_TYPE=3`, megállítja az alkalmazás indulását, és a hiba megnevezi a változót. Ugyanígy megállítja az a beállítás, amellyel a kliens nem működhet: a cím, amely nem URL, a tárolólemez, amely az alkalmazásodban nem létezik, vagy a használhatatlan tanúsítványfájl.

A hiányzó API-kulcs nem állítja meg az alkalmazást, mert a tesztjeidhez nem kell kulcs.

A cache store-t a csomag induláskor nem tudja ellenőrizni. Ha a `SZAMLAZZHU_SESSION_CACHE_STORE` olyan store-t nevez meg, amely az alkalmazásodban nincs, minden kérés pánikol, mielőtt elmenne.

## Beállítások felülírása kódból

A `szamlazzhu.New`-nak átadott függvény azután fut, hogy a csomag felolvasta a környezetet, így egyes beállításokat külön is módosíthat:

```go
szamlazzhu.New(func(cfg *szamlazzhu.Config) {
	cfg.ResponseType = szamlazzhu.ResponseXML
	cfg.StoragePDFPath = "invoices"
	cfg.SessionTTL = 30 * time.Minute
})
```

Öt beállításnak nincs változója, ezek csak itt állíthatók:

| Mező | Mit állít be | Alapérték |
| --- | --- | --- |
| `StoragePDFPath` | A mentett PDF-ek könyvtára a lemezen. | `szamlazzhu/pdf` |
| `StorageXMLPath` | A mentett válaszok könyvtára a lemezen. | `szamlazzhu/xml` |
| `SessionCachePrefix` | A munkamenet-azonosító cache-kulcsának előtagja. | `szamlazzhu_session_` |
| `SessionTTL` | Meddig őrzi a kliens a munkamenet-azonosítót. | egy óra |
| `Headers` | A minden kéréssel elküldött [fejlécek](kapcsolat.md#egyedi-fejlécek). | nincs |

Az üres könyvtár a lemez gyökerét jelenti.

## A beállítások kiolvasása

A `Config` a kliens beállításainak másolatát adja vissza:

```go
cfg := szamlazzhu.From(ctx).Config()

if cfg.APIKey == "" {
	slog.WarnContext(ctx, "The szamlazz.hu API key is missing.", "config", cfg)
}
```

A kiírt vagy naplózott beállításokban, illetve kliensben soha nem látszik az API-kulcs, sem egy fejléc értéke.

## Másik szamlazz.hu-fiók

A `szamlazzhu.NewClient` saját beállításokkal rendelkező klienst ad vissza, például egy bérlő (tenant) API-kulcsával. Indulj ki a telepített kliens beállításaiból:

```go
func TenantClient(ctx context.Context, tenant, apiKey string) (*szamlazzhu.Client, error) {
	cfg := szamlazzhu.From(ctx).Config()
	cfg.APIKey = apiKey
	cfg.StoragePDFPath = "invoices/" + tenant

	return szamlazzhu.NewClient(cfg)
}
```

- A mentett PDF a bizonylat számáról kapja a nevét. Két fiók ugyanazt a számot is kioszthatja, ezért adj minden fióknak külön könyvtárat.
- Minden API-kulcsnak saját munkamenete van.
- A `NewClient` hibát ad vissza, ha a beállításokkal a kliens nem működhet. A tárolólemezt nem tudja ellenőrizni: ha az alkalmazásodban nincs ilyen lemez, a kérések sikerülnek, a kliens pedig naplózza, hogy [nem tudta eltárolni a fájlokat](mentett-fajlok.md#ha-egy-fájl-nem-tárolható).
- A tanúsítványfájllal beállított kliens saját kapcsolatokat tart fenn, ezért őrizd meg, és ne hozz létre újat minden kéréshez.

A `szamlazzhu.DefaultConfig` az üres környezet beállításait adja vissza, olyan klienshez, amely nem a telepítettből indul ki.

## A válasz típusa

Szöveges válasznál (`1`) a szamlazz.hu a számlakérésre a bizonylat adatait a válaszfejlécekben, a PDF-et a törzsben küldi. XML-válasznál (`2`) a törzs egy XML-dokumentum, amely a PDF-et base64 szövegként tartalmazza. A kliens mindkettőt ugyanabba az `InvoiceResponse`-ba olvassa, így a beállításnak csak akkor van jelentősége, ha [a válaszokat is mented](mentett-fajlok.md#a-válaszok).

A beállítás a számlakérésekre vonatkozik. A jóváírás rögzítésére mindig szöveges válasz érkezik; a számlaadatok lekérdezésére, a nyugtakérésekre és az adózó lekérdezésére mindig XML-dokumentum.

## Áttérés a PHP-csomagról

A PHP-csomag néhány beállítása itt nincs meg, vagy másképp értendő. Lásd: [Áttérés a PHP-csomagról](atteres-a-php-csomagrol.md#beállítások).
