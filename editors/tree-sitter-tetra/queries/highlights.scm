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
["module" "import" "as" "pub" "func" "let" "var" "const" "type" "typealias" "struct" "union"
 "enum" "state" "view" "service" "actor" "protocol" "impl" "extension" "extern" "static" "repr"
 "unsafe" "uses" "test" "bench" "expect" "mut" "move" "borrow" "consume" "inout" "fn" "fun"
 "closure" "async" "val" "property" "capsule"] @keyword
["manifest" "workspace" "member"] @keyword.manifest
["if" "else" "case" "for" "in" "while" "break" "continue" "return"
 "throws" "throw" "try"] @keyword.control
; Words that no rule of the grammar uses yet. `tools/editor_words` writes this list.
((identifier) @keyword (#any-of? @keyword
    "await" "catch" "defer" "false" "free" "match" "none" "print"
    "true"))
["+" "-" "*" "/" "=" "==" "!=" "->" "<" ">" "<=" ">=" "&&" "||"] @operator
