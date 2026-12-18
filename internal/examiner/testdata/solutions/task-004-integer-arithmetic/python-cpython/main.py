import sys


def parse_int(value):
    if value == "":
        raise ValueError("empty")
    if value[0] in "+-":
        if len(value) == 1 or not value[1:].isdigit():
            raise ValueError("invalid")
        return int(value)
    if not value.isdigit():
        raise ValueError("invalid")
    return int(value)


def trunc_div(a, b):
    q = abs(a) // abs(b)
    return q if (a >= 0) == (b >= 0) else -q


def main():
    if len(sys.argv) != 3:
        print("invalid arguments", file=sys.stderr)
        raise SystemExit(2)
    try:
        a = parse_int(sys.argv[1])
        b = parse_int(sys.argv[2])
    except ValueError:
        print("invalid arguments", file=sys.stderr)
        raise SystemExit(2)
    if b == 0:
        print("invalid arguments", file=sys.stderr)
        raise SystemExit(2)
    print(f"{a} + {b} = {a + b}")
    print(f"{a} - {b} = {a - b}")
    print(f"{a} * {b} = {a * b}")
    print(f"{a} / {b} = {trunc_div(a, b)}")


if __name__ == "__main__":
    main()
