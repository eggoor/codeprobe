import sys


def main():
    if len(sys.argv) != 2:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)
    arg = sys.argv[1]
    if arg == "" or not arg.isdigit():
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)
    n = int(arg)
    if n < 0 or n > 20:
        print("invalid input", file=sys.stderr)
        raise SystemExit(2)
    result = 1
    for i in range(2, n + 1):
        result *= i
    print(result)


if __name__ == "__main__":
    main()
