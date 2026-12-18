import sys


def parse_lines(text):
    rows = []
    for line in text.splitlines():
        if line.strip() == "":
            continue
        parts = line.split(",")
        if len(parts) != 4:
            raise ValueError("bad")
        region, product, units_s, price_s = parts
        if region == "" or product == "":
            raise ValueError("bad")
        if any(ch.isspace() or ch == "," for ch in region) or any(ch.isspace() or ch == "," for ch in product):
            raise ValueError("bad")
        if not units_s.isdigit() or not price_s.isdigit():
            raise ValueError("bad")
        units = int(units_s)
        price = int(price_s)
        if units <= 0 or price < 0:
            raise ValueError("bad")
        rows.append({"region": region, "product": product, "units": units, "unit_price_cents": price})
    return rows


def money(cents):
    return str(cents // 100) + "." + str(cents % 100).zfill(2)


def build_report(rows):
    regions = {}
    for row in rows:
        regions.setdefault(row["region"], []).append(row)
    region_names = sorted(regions.keys())
    report_regions = []
    grand = 0
    for region in region_names:
        products = []
        for p in regions[region]:
            revenue = p["units"] * p["unit_price_cents"]
            products.append({
                "product": p["product"],
                "units": p["units"],
                "unit_price_cents": p["unit_price_cents"],
                "revenue": revenue,
            })
        products.sort(key=lambda p: (-p["revenue"], p["product"]))
        subtotal = sum(p["revenue"] for p in products)
        grand += subtotal
        report_regions.append({"region": region, "products": products, "subtotal": subtotal})
    return report_regions, grand


def report_text(report_regions, grand):
    lines = []
    for region in report_regions:
        lines.append("# " + region["region"])
        for p in region["products"]:
            lines.append(f"{p['product']} {p['units']} {money(p['unit_price_cents'])} {money(p['revenue'])}")
        lines.append("subtotal " + money(region["subtotal"]))
    lines.append("grand total " + money(grand))
    return "\n".join(lines)


def report_csv(report_regions, grand):
    lines = ["region,product,units,unit_price,revenue"]
    for region in report_regions:
        for p in region["products"]:
            lines.append(f"{region['region']},{p['product']},{p['units']},{money(p['unit_price_cents'])},{money(p['revenue'])}")
        lines.append(f"{region['region']},SUBTOTAL,,,{money(region['subtotal'])}")
    lines.append(f",GRAND TOTAL,,,{money(grand)}")
    return "\n".join(lines)


def report_markdown(report_regions, grand):
    lines = [
        "| region | product | units | unit_price | revenue |",
        "| --- | --- | ---: | ---: | ---: |",
    ]
    for region in report_regions:
        for p in region["products"]:
            lines.append(f"| {region['region']} | {p['product']} | {p['units']} | {money(p['unit_price_cents'])} | {money(p['revenue'])} |")
        lines.append(f"| {region['region']} | SUBTOTAL |  |  | {money(region['subtotal'])} |")
    lines.append(f"|  | GRAND TOTAL |  |  | {money(grand)} |")
    return "\n".join(lines)


def report_json(report_regions, grand):
    parts = []
    parts.append('{"regions":[')
    for i, region in enumerate(report_regions):
        if i > 0:
            parts.append(",")
        parts.append('{"region":')
        parts.append(json_string(region["region"]))
        parts.append(',"products":[')
        for j, p in enumerate(region["products"]):
            if j > 0:
                parts.append(",")
            parts.append('{"product":')
            parts.append(json_string(p["product"]))
            parts.append(',"units":')
            parts.append(str(p["units"]))
            parts.append(',"unit_price":"')
            parts.append(money(p["unit_price_cents"]))
            parts.append('","revenue":"')
            parts.append(money(p["revenue"]))
            parts.append('"}')
        parts.append('],"subtotal":"')
        parts.append(money(region["subtotal"]))
        parts.append('"}')
    parts.append('],"grand_total":"')
    parts.append(money(grand))
    parts.append('"}')
    return "".join(parts)


def json_string(value):
    out = ['"']
    for ch in value:
        if ch == '"' or ch == '\\':
            out.append('\\')
            out.append(ch)
        elif ord(ch) < 0x20:
            out.append('\\u%04x' % ord(ch))
        else:
            out.append(ch)
    out.append('"')
    return "".join(out)


def main():
    if len(sys.argv) != 2:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)
    fmt = sys.argv[1]
    try:
        rows = parse_lines(sys.stdin.read())
    except ValueError:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)

    report_regions, grand = build_report(rows)

    if fmt == "text":
        print(report_text(report_regions, grand))
    elif fmt == "csv":
        print(report_csv(report_regions, grand))
    elif fmt == "markdown":
        print(report_markdown(report_regions, grand))
    elif fmt == "json":
        print(report_json(report_regions, grand))
    else:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)


if __name__ == "__main__":
    main()
