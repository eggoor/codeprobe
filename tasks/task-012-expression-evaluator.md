---
id: task-012-expression-evaluator
title: Expression evaluator
difficulty: expert
language: any
timeout_seconds: 240
---
## Prompt

Create a command-line application that reads statements from standard input, one per line, and evaluates them.

A statement is either an assignment `name = expression` or an expression. An assignment stores the integer value of the expression in the variable and prints nothing. An expression prints its integer value on a line to standard output.

Expressions support integer literals (decimal digits), variable names (`[A-Za-z_][A-Za-z0-9_]*`), parentheses, binary `+` `-` `*` `/` `%` `**`, and unary `-`. Whitespace around tokens is optional. Precedence from low to high is: `+` and `-`, then `*` `/` `%`, then unary `-`, then `**`. `+` `-` `*` `/` `%` are left-associative; `**` is right-associative. The right operand of `**` may start with unary `-` (so `2 ** -1` is parsed as `2 ** (-1)`). Examples: `-2 ** 2` is `-4`, and `2 ** 3 ** 2` is `512`.

Integers are signed 64-bit (range `-9223372036854775808` to `9223372036854775807`). A literal or operation result outside that range is an overflow error. Division truncates toward zero. The remainder has the sign of the dividend: `-7 % 2` is `-1` and `7 % -2` is `1`.

Errors do not stop the program. For a line that cannot be executed, print `error line N: <reason>` to standard output and continue with the next line. `N` is the 1-based input line number. Blank lines (empty or whitespace only) are ignored but still count for `N`. A failed assignment leaves the target variable unchanged (or undefined if it was not defined before).

The reason is exactly one of: `syntax`, `undefined NAME` (where `NAME` is the undefined variable name), `division by zero`, `negative exponent`, `overflow`. Syntax errors are detected before evaluation. During evaluation, operands and operators are evaluated left to right and the first evaluation error wins. An assignment is a line whose first token is a variable name and whose second token is `=`.

On end of input exit with code 0.

## Requirements

- Provide a complete, self-contained submission that can be built and executed.
- Read all of standard input as UTF-8 and process it line by line in order.
- Support assignment and expression statements as defined above.
- Support `+ - * / % **`, parentheses, unary `-`, integer literals, and variables matching `[A-Za-z_][A-Za-z0-9_]*`.
- Apply the stated precedence and associativity, including `-2 ** 2 == -4` and right-associative `**`.
- Use signed 64-bit integer arithmetic; report `overflow` for out-of-range literals or results.
- Truncate division toward zero and give the remainder the sign of the dividend.
- For each expression statement print the value followed by `\n` to standard output. Print nothing for a successful assignment.
- On error print `error line N: <reason>` followed by `\n` to standard output, continue processing, and leave the assignment target unchanged on a failed assignment.
- Use the exact reasons `syntax`, `undefined NAME`, `division by zero`, `negative exponent`, `overflow`.
- Detect syntax errors before evaluation; evaluate left to right and report the first evaluation error.
- Ignore blank lines but count them in line numbers. Exit with code 0.
- Do not depend on third-party packages or external services.

## Acceptance Criteria

- The submission builds successfully.
- Expressions evaluate with the specified precedence, associativity, division, remainder, and variable semantics.
- Errors use the exact format and reasons, do not stop processing, and do not partially assign.
- Line numbers count blank lines and evaluation reports the first left-to-right error.
- Overflow is reported for out-of-range literals and results.

## Execution

```json
{
  "runs": [
    {
      "name": "basic",
      "timeout_seconds": 30,
      "stdin": "1 + 2 * 3\n(1 + 2) * 3\n10 / 3\n10 % 3\n7 - 4 - 1\n2 ** 3 ** 2\n-2 ** 2\n(-2) ** 2\n",
      "checks": [
        {"name": "basic-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "basic-output", "type": "stdout_equals", "value": "7\n9\n3\n1\n2\n512\n-4\n4\n"}
      ]
    },
    {
      "name": "variables",
      "timeout_seconds": 30,
      "stdin": "x = 10\ny = x * 2 + 3\nx\ny\nx = x + 5\nx\nz = y - x\nz\n",
      "checks": [
        {"name": "variables-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "variables-output", "type": "stdout_equals", "value": "10\n23\n15\n8\n"}
      ]
    },
    {
      "name": "signs",
      "timeout_seconds": 30,
      "stdin": "-7 / 2\n7 / -2\n-7 / -2\n-7 % 2\n7 % -2\n-7 % -2\n0 % 5\n-9 / 2\n9 % -2\n",
      "checks": [
        {"name": "signs-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "signs-output", "type": "stdout_equals", "value": "-3\n-3\n3\n-1\n1\n-1\n0\n-4\n1\n"}
      ]
    },
    {
      "name": "errors-and-continuation",
      "timeout_seconds": 30,
      "stdin": "x = 5\n1 +\n\nx = 1 / 0\nx\nx = y + 1\nx\n2 ** -1\n10 % 0\nx = 99\nx\n",
      "checks": [
        {"name": "errors-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "errors-output", "type": "stdout_equals", "value": "error line 2: syntax\nerror line 4: division by zero\n5\nerror line 6: undefined y\n5\nerror line 8: negative exponent\nerror line 9: division by zero\n99\n"}
      ]
    },
    {
      "name": "overflow-and-order",
      "timeout_seconds": 30,
      "stdin": "a = 9223372036854775807\na + 1\na * 2\n0 - a - 1\n0 - a - 2\nc = 10\nc = a + 1\nc\nundef + 1 / 0\n1 / 0 + undef\n2 ** 63\n(-2) ** 63\n",
      "checks": [
        {"name": "overflow-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "overflow-output", "type": "stdout_equals", "value": "error line 2: overflow\nerror line 3: overflow\n-9223372036854775808\nerror line 5: overflow\nerror line 7: overflow\n10\nerror line 9: undefined undef\nerror line 10: division by zero\nerror line 11: overflow\n-9223372036854775808\n"}
      ]
    },
    {
      "name": "syntax-and-names",
      "timeout_seconds": 30,
      "stdin": "1 + * 2\n(1 + 2\nx = = 1\n()\n42\nfoo_2 = -5 + 3\nBar1 = foo_2 * -2\nBar1\nfoo_2\n3 - -2\n2 ** 10\n",
      "checks": [
        {"name": "syntax-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "syntax-output", "type": "stdout_equals", "value": "error line 1: syntax\nerror line 2: syntax\nerror line 3: syntax\nerror line 4: syntax\n42\n4\n-2\n5\n1024\n"}
      ]
    },
    {
      "name": "empty",
      "timeout_seconds": 30,
      "stdin": "",
      "checks": [
        {"name": "empty-exit-code", "type": "exit_code", "exit_code": 0},
        {"name": "empty-output", "type": "stdout_equals", "value": ""}
      ]
    }
  ],
  "source_policy": {
    "max_files": 16,
    "max_bytes": 262144,
    "forbid_package_references": true
  }
}
```
