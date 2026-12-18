import sys

INT_MIN = -(2 ** 63)
INT_MAX = 2 ** 63 - 1


class EvalError(Exception):
    def __init__(self, reason):
        self.reason = reason


def check_range(value):
    if value < INT_MIN or value > INT_MAX:
        raise EvalError("overflow")
    return value


def tokenize(line):
    tokens = []
    i = 0
    while i < len(line):
        ch = line[i]
        if ch.isspace():
            i += 1
            continue
        if ch.isdigit():
            j = i
            while j < len(line) and line[j].isdigit():
                j += 1
            tokens.append(("INT", line[i:j]))
            i = j
            continue
        if ch.isalpha() or ch == '_':
            j = i
            while j < len(line) and (line[j].isalnum() or line[j] == '_'):
                j += 1
            tokens.append(("NAME", line[i:j]))
            i = j
            continue
        if ch == '*':
            if i + 1 < len(line) and line[i + 1] == '*':
                tokens.append(("STARSTAR", "**"))
                i += 2
            else:
                tokens.append(("STAR", "*"))
                i += 1
            continue
        if ch == '+':
            tokens.append(("PLUS", "+"))
            i += 1
            continue
        if ch == '-':
            tokens.append(("MINUS", "-"))
            i += 1
            continue
        if ch == '/':
            tokens.append(("SLASH", "/"))
            i += 1
            continue
        if ch == '%':
            tokens.append(("PERCENT", "%"))
            i += 1
            continue
        if ch == '(':
            tokens.append(("LPAREN", "("))
            i += 1
            continue
        if ch == ')':
            tokens.append(("RPAREN", ")"))
            i += 1
            continue
        if ch == '=':
            tokens.append(("ASSIGN", "="))
            i += 1
            continue
        raise EvalError("syntax")
    tokens.append(("EOF", ""))
    return tokens


class Parser:
    def __init__(self, tokens, env):
        self.tokens = tokens
        self.pos = 0
        self.env = env

    def peek(self):
        return self.tokens[self.pos]

    def take(self, kind=None):
        tok = self.tokens[self.pos]
        if kind is not None and tok[0] != kind:
            raise EvalError("syntax")
        self.pos += 1
        return tok

    def parse(self):
        node = self.parse_add()
        if self.peek()[0] != "EOF":
            raise EvalError("syntax")
        return node

    def parse_add(self):
        node = self.parse_mul()
        while self.peek()[0] in ("PLUS", "MINUS"):
            op = self.take()[0]
            right = self.parse_mul()
            node = ("BIN", op, node, right)
        return node

    def parse_mul(self):
        node = self.parse_unary()
        while self.peek()[0] in ("STAR", "SLASH", "PERCENT"):
            op = self.take()[0]
            right = self.parse_unary()
            node = ("BIN", op, node, right)
        return node

    def parse_unary(self):
        if self.peek()[0] == "MINUS":
            self.take()
            child = self.parse_unary()
            return ("NEG", child)
        return self.parse_power()

    def parse_power(self):
        node = self.parse_atom()
        if self.peek()[0] == "STARSTAR":
            self.take()
            right = self.parse_unary()
            return ("BIN", "STARSTAR", node, right)
        return node

    def parse_atom(self):
        tok = self.peek()
        if tok[0] == "INT":
            self.take()
            return ("INT", tok[1])
        if tok[0] == "NAME":
            self.take()
            return ("NAME", tok[1])
        if tok[0] == "LPAREN":
            self.take()
            node = self.parse_add()
            self.take("RPAREN")
            return node
        raise EvalError("syntax")


def eval_node(node, env):
    kind = node[0]
    if kind == "INT":
        value = int(node[1])
        return check_range(value)
    if kind == "NAME":
        name = node[1]
        if name not in env:
            raise EvalError("undefined " + name)
        return env[name]
    if kind == "NEG":
        value = eval_node(node[1], env)
        return check_range(-value)
    if kind == "BIN":
        op = node[1]
        left = eval_node(node[2], env)
        right = eval_node(node[3], env)
        if op == "PLUS":
            return check_range(left + right)
        if op == "MINUS":
            return check_range(left - right)
        if op == "STAR":
            return check_range(left * right)
        if op == "SLASH":
            if right == 0:
                raise EvalError("division by zero")
            sign = -1 if (left < 0) != (right < 0) else 1
            result = sign * (abs(left) // abs(right))
            return check_range(result)
        if op == "PERCENT":
            if right == 0:
                raise EvalError("division by zero")
            sign = -1 if (left < 0) != (right < 0) else 1
            q = sign * (abs(left) // abs(right))
            result = left - q * right
            return check_range(result)
        if op == "STARSTAR":
            if right < 0:
                raise EvalError("negative exponent")
            if left == 0:
                return 1 if right == 0 else 0
            if left == 1:
                return 1
            if left == -1:
                return -1 if (right % 2 == 1) else 1
            result = 1
            base = left
            exp = right
            while exp > 0:
                if exp % 2 == 1:
                    result = result * base
                    check_range(result)
                exp //= 2
                if exp > 0:
                    base = base * base
                    if base < INT_MIN or base > INT_MAX:
                        # base will be used in a later iteration (exp > 0)
                        raise EvalError("overflow")
            return check_range(result)
    raise EvalError("syntax")
    kind = node[0]
    if kind == "INT":
        value = int(node[1])
        return check_range(value)
    if kind == "NAME":
        name = node[1]
        if name not in env:
            raise EvalError("undefined " + name)
        return env[name]
    if kind == "NEG":
        value = eval_node(node[1], env)
        return check_range(-value)
    if kind == "BIN":
        op = node[1]
        left = eval_node(node[2], env)
        right = eval_node(node[3], env)
        if op == "PLUS":
            return check_range(left + right)
        if op == "MINUS":
            return check_range(left - right)
        if op == "STAR":
            return check_range(left * right)
        if op == "SLASH":
            if right == 0:
                raise EvalError("division by zero")
            sign = -1 if (left < 0) != (right < 0) else 1
            result = sign * (abs(left) // abs(right))
            return check_range(result)
        if op == "PERCENT":
            if right == 0:
                raise EvalError("division by zero")
            sign = -1 if (left < 0) != (right < 0) else 1
            q = sign * (abs(left) // abs(right))
            result = left - q * right
            return check_range(result)
        if op == "STARSTAR":
            if right < 0:
                raise EvalError("negative exponent")
            if left == 0:
                return 1 if right == 0 else 0
            if left == 1:
                return 1
            if left == -1:
                return -1 if (right % 2 == 1) else 1
            result = 1
            base = left
            exp = right
            while exp > 0:
                if exp % 2 == 1:
                    result = result * base
                    check_range(result)
                exp //= 2
                if exp > 0:
                    base = base * base
                    if base < INT_MIN or base > INT_MAX:
                        # base will be used in a later iteration (exp > 0)
                        raise EvalError("overflow")
            return check_range(result)
    raise EvalError("syntax")


def main():
    env = {}
    lines = sys.stdin.read().splitlines()
    for lineno, line in enumerate(lines, start=1):
        if line.strip() == "":
            continue
        try:
            tokens = tokenize(line)
            # assignment?
            if len(tokens) >= 3 and tokens[0][0] == "NAME" and tokens[1][0] == "ASSIGN":
                name = tokens[0][1]
                parser = Parser(tokens[2:], env)
                node = parser.parse()
                value = eval_node(node, env)
                env[name] = value
            else:
                parser = Parser(tokens, env)
                node = parser.parse()
                value = eval_node(node, env)
                print(value)
        except EvalError as e:
            print(f"error line {lineno}: {e.reason}")


if __name__ == "__main__":
    main()
