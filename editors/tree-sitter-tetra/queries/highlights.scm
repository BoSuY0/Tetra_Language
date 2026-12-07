(comment) @comment
(string) @string
(number) @number
(boolean) @constant.builtin
(function_declaration name: (identifier) @function)
(call_expression function: (identifier) @function.call)
(call_expression function: (member_expression name: (identifier) @function.method.call))
(aggregate_declaration name: (identifier) @type)
(parameter name: (identifier) @variable.parameter)
(field_declaration name: (identifier) @variable.member)
(annotation (identifier) @attribute)
["module" "import" "as" "pub" "func" "let" "var" "const" "type" "struct" "enum" "state"
 "actor" "protocol" "impl" "extend" "extension" "unsafe" "uses" "test" "bench" "expect" "mut"
 "ref" "move" "fn" "fun" "async" "val" "manifest" "workspace" "member" "capsule"] @keyword
["if" "elif" "else" "for" "in" "while" "loop" "break" "continue" "return"
 "throws" "throw" "try"] @keyword.control
["+" "-" "*" "/" "=" "==" "!=" "->" "<" ">" "<=" ">=" "&&" "||"] @operator
