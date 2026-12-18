import json
import sys


def fail():
    print("invalid input", file=sys.stderr)
    raise SystemExit(2)


def main():
    text = sys.stdin.read()
    if text == "":
        return
    try:
        data = json.loads(text)
    except Exception:
        fail()
    if not isinstance(data, list):
        fail()
    rows = []
    for item in data:
        if not isinstance(item, dict):
            fail()
        if set(item.keys()) != {"name", "score"}:
            fail()
        name = item["name"]
        score = item["score"]
        if not isinstance(name, str) or isinstance(score, bool) or not isinstance(score, int):
            fail()
        rows.append((name, score))
    rows.sort(key=lambda row: (-row[1], row[0]))
    for name, score in rows:
        print(f"{name}: {score}")


if __name__ == "__main__":
    main()
