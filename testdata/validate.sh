#!/usr/bin/env bash

# Validates the request fixtures under `requests/` against the XSDs szamlazz.hu publishes.
#
# Usage: testdata/validate.sh
#
# Needs curl and xmllint. The tests prove that the port sends what the fixtures hold, so a
# fixture that validates here shows that the port's request follows the published schema.

set -euo pipefail

cd "$(dirname "$0")"

# These fixtures cannot validate, so they are left out:
# - the first three leave out parts the XSD requires, to show how unset values are sent;
# - the Transoflex waybill sends `shippingID` as the szamlazz.hu SDK does, while the XSD names
#   the element `shipmentID`.
skipped=(
    invoice_minimal
    invoice_empty_parts
    invoice_xml_response_settings
    invoice_waybill_transoflex
)

schemas="$(mktemp -d)"
trap 'rm -rf "$schemas"' EXIT

# The directory of a document's XSD under https://www.szamlazz.hu/szamla/docs/xsds/.
xsd_directory() {
    case "$1" in
        xmlszamla) echo agent ;;
        xmlszamlast) echo agentst ;;
        xmlszamlakifiz) echo agentkifiz ;;
        xmlszamlaxml) echo agentxml ;;
        xmlszamlapdf) echo agentpdf ;;
        xmlszamladbkdel) echo dijbekerodel ;;
        xmlnyugtacreate) echo nyugtacreate ;;
        xmlnyugtast) echo nyugtast ;;
        xmlnyugtasend) echo nyugtasend ;;
        xmlnyugtaget) echo nyugtaget ;;
        xmltaxpayer) echo taxpayer ;;
        *) return 1 ;;
    esac
}

status=0

for fixture in requests/*.xml; do
    name="$(basename "$fixture" .xml)"

    if [[ " ${skipped[*]} " == *" $name "* ]]; then
        continue
    fi

    root="$(xmllint --xpath 'local-name(/*)' "$fixture")"

    if ! directory="$(xsd_directory "$root")"; then
        echo "$fixture: no XSD is known for <$root>" >&2
        status=1

        continue
    fi

    schema="$schemas/$root.xsd"

    if [[ ! -f "$schema" ]]; then
        curl --fail --silent --show-error --location --output "$schema" \
            "https://www.szamlazz.hu/szamla/docs/xsds/$directory/$root.xsd"
    fi

    xmllint --noout --schema "$schema" "$fixture" || status=1
done

exit "$status"
