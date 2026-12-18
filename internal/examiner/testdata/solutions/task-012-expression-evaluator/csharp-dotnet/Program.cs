using System.Globalization;
using System.Numerics;
using System.Text;

return EvalApp.Run();

sealed class EvalException : Exception
{
    public EvalException(string reason) : base(reason)
    {
        Reason = reason;
    }

    public string Reason { get; }
}

enum TokKind
{
    Int,
    Name,
    Plus,
    Minus,
    Star,
    Slash,
    Percent,
    StarStar,
    LParen,
    RParen,
    Assign,
    Eof,
}

readonly record struct Token(TokKind Kind, string Text);

abstract record Node;
sealed record IntNode(string Text) : Node;
sealed record NameNode(string Name) : Node;
sealed record NegNode(Node Child) : Node;
sealed record BinNode(TokKind Op, Node Left, Node Right) : Node;

static class EvalApp
{
    public static int Run()
    {
        string input = Console.In.ReadToEnd();
        string[] lines = input.Split('\n');
        // Split('\n') keeps a trailing empty element if input ends with \n;
        // but we need to preserve actual lines. Better handle manually.
        // Actually splitlines behavior: "a\n".Split('\n') gives ["a",""]
        // which would add an extra blank line. We must be careful.
        var list = new List<string>();
        int start = 0;
        for (int i = 0; i < input.Length; i++)
        {
            if (input[i] == '\n')
            {
                int len = i - start;
                if (len > 0 && input[start + len - 1] == '\r')
                {
                    len--;
                }
                list.Add(input.Substring(start, len));
                start = i + 1;
            }
        }
        if (start < input.Length)
        {
            int len = input.Length - start;
            if (len > 0 && input[start + len - 1] == '\r')
            {
                len--;
            }
            list.Add(input.Substring(start, len));
        }

        var env = new Dictionary<string, long>(StringComparer.Ordinal);
        for (int i = 0; i < list.Count; i++)
        {
            int lineNo = i + 1;
            string line = list[i];
            if (string.IsNullOrWhiteSpace(line))
            {
                continue;
            }

            try
            {
                List<Token> tokens = Tokenize(line);
                if (tokens.Count >= 3 && tokens[0].Kind == TokKind.Name && tokens[1].Kind == TokKind.Assign)
                {
                    string name = tokens[0].Text;
                    var parser = new Parser(tokens, 2);
                    Node node = parser.Parse();
                    long value = Eval(node, env);
                    env[name] = value;
                }
                else
                {
                    var parser = new Parser(tokens, 0);
                    Node node = parser.Parse();
                    long value = Eval(node, env);
                    Console.WriteLine(value.ToString(CultureInfo.InvariantCulture));
                }
            }
            catch (EvalException ex)
            {
                Console.WriteLine("error line " + lineNo.ToString(CultureInfo.InvariantCulture) + ": " + ex.Reason);
            }
        }

        return 0;
    }

    static List<Token> Tokenize(string line)
    {
        var tokens = new List<Token>();
        int i = 0;
        while (i < line.Length)
        {
            char ch = line[i];
            if (char.IsWhiteSpace(ch))
            {
                i++;
                continue;
            }

            if (char.IsDigit(ch))
            {
                int j = i;
                while (j < line.Length && char.IsDigit(line[j]))
                {
                    j++;
                }

                tokens.Add(new Token(TokKind.Int, line.Substring(i, j - i)));
                i = j;
                continue;
            }

            if (char.IsLetter(ch) || ch == '_')
            {
                int j = i;
                while (j < line.Length && (char.IsLetterOrDigit(line[j]) || line[j] == '_'))
                {
                    j++;
                }

                tokens.Add(new Token(TokKind.Name, line.Substring(i, j - i)));
                i = j;
                continue;
            }

            if (ch == '*')
            {
                if (i + 1 < line.Length && line[i + 1] == '*')
                {
                    tokens.Add(new Token(TokKind.StarStar, "**"));
                    i += 2;
                }
                else
                {
                    tokens.Add(new Token(TokKind.Star, "*"));
                    i += 1;
                }

                continue;
            }

            switch (ch)
            {
                case '+': tokens.Add(new Token(TokKind.Plus, "+")); i++; break;
                case '-': tokens.Add(new Token(TokKind.Minus, "-")); i++; break;
                case '/': tokens.Add(new Token(TokKind.Slash, "/")); i++; break;
                case '%': tokens.Add(new Token(TokKind.Percent, "%")); i++; break;
                case '(': tokens.Add(new Token(TokKind.LParen, "(")); i++; break;
                case ')': tokens.Add(new Token(TokKind.RParen, ")")); i++; break;
                case '=': tokens.Add(new Token(TokKind.Assign, "=")); i++; break;
                default:
                    throw new EvalException("syntax");
            }
        }

        tokens.Add(new Token(TokKind.Eof, ""));
        return tokens;
    }


    sealed class Parser
    {
        private readonly List<Token> _tokens;
        private int _pos;

        public Parser(List<Token> tokens, int pos)
        {
            _tokens = tokens;
            _pos = pos;
        }

        Token Peek() => _tokens[_pos];

        Token Take()
        {
            Token t = _tokens[_pos];
            _pos++;
            return t;
        }

        void Expect(TokKind kind)
        {
            if (Peek().Kind != kind)
            {
                throw new EvalException("syntax");
            }

            _pos++;
        }

        public Node Parse()
        {
            Node node = ParseAdd();
            if (Peek().Kind != TokKind.Eof)
            {
                throw new EvalException("syntax");
            }

            return node;
        }

        Node ParseAdd()
        {
            Node node = ParseMul();
            while (Peek().Kind == TokKind.Plus || Peek().Kind == TokKind.Minus)
            {
                TokKind op = Take().Kind;
                Node right = ParseMul();
                node = new BinNode(op, node, right);
            }

            return node;
        }

        Node ParseMul()
        {
            Node node = ParseUnary();
            while (Peek().Kind == TokKind.Star || Peek().Kind == TokKind.Slash || Peek().Kind == TokKind.Percent)
            {
                TokKind op = Take().Kind;
                Node right = ParseUnary();
                node = new BinNode(op, node, right);
            }

            return node;
        }

        Node ParseUnary()
        {
            if (Peek().Kind == TokKind.Minus)
            {
                Take();
                Node child = ParseUnary();
                return new NegNode(child);
            }

            return ParsePower();
        }

        Node ParsePower()
        {
            Node node = ParseAtom();
            if (Peek().Kind == TokKind.StarStar)
            {
                Take();
                Node right = ParseUnary();
                return new BinNode(TokKind.StarStar, node, right);
            }

            return node;
        }

        Node ParseAtom()
        {
            Token tok = Peek();
            if (tok.Kind == TokKind.Int)
            {
                Take();
                return new IntNode(tok.Text);
            }

            if (tok.Kind == TokKind.Name)
            {
                Take();
                return new NameNode(tok.Text);
            }

            if (tok.Kind == TokKind.LParen)
            {
                Take();
                Node node = ParseAdd();
                Expect(TokKind.RParen);
                return node;
            }

            throw new EvalException("syntax");
        }
    }

    static long Eval(Node node, Dictionary<string, long> env)
    {
        switch (node)
        {
            case IntNode intNode:
            {
                if (!BigInteger.TryParse(intNode.Text, NumberStyles.None, CultureInfo.InvariantCulture, out BigInteger bi))
                {
                    throw new EvalException("syntax");
                }

                if (bi < long.MinValue || bi > long.MaxValue)
                {
                    throw new EvalException("overflow");
                }

                return (long)bi;
            }
            case NameNode nameNode:
            {
                if (!env.TryGetValue(nameNode.Name, out long value))
                {
                    throw new EvalException("undefined " + nameNode.Name);
                }

                return value;
            }
            case NegNode negNode:
            {
                long value = Eval(negNode.Child, env);
                try
                {
                    checked
                    {
                        return -value;
                    }
                }
                catch (OverflowException)
                {
                    throw new EvalException("overflow");
                }
            }
            case BinNode binNode:
            {
                long left = Eval(binNode.Left, env);
                long right = Eval(binNode.Right, env);
                try
                {
                    checked
                    {
                        switch (binNode.Op)
                        {
                            case TokKind.Plus:
                                return left + right;
                            case TokKind.Minus:
                                return left - right;
                            case TokKind.Star:
                                return left * right;
                            case TokKind.Slash:
                                if (right == 0)
                                {
                                    throw new EvalException("division by zero");
                                }

                                return left / right;
                            case TokKind.Percent:
                                if (right == 0)
                                {
                                    throw new EvalException("division by zero");
                                }

                                if (right == -1)
                                {
                                    return 0;
                                }

                                return left % right;
                            case TokKind.StarStar:
                                return Pow(left, right);
                            default:
                                throw new EvalException("syntax");
                        }
                    }
                }
                catch (OverflowException)
                {
                    throw new EvalException("overflow");
                }
            }
            default:
                throw new EvalException("syntax");
        }
    }

    static long Pow(long left, long right)
    {
        if (right < 0)
        {
            throw new EvalException("negative exponent");
        }

        if (left == 0)
        {
            return right == 0 ? 1 : 0;
        }

        if (left == 1)
        {
            return 1;
        }

        if (left == -1)
        {
            return (right % 2 == 1) ? -1 : 1;
        }

        long result = 1;
        long baseVal = left;
        long exp = right;
        checked
        {
            while (exp > 0)
            {
                if ((exp % 2) == 1)
                {
                    result = result * baseVal;
                }

                exp /= 2;
                if (exp > 0)
                {
                    baseVal = baseVal * baseVal;
                }
            }
        }

        return result;
    }
}
