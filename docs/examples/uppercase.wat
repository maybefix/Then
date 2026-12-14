(module
 (memory (export "memory") 1)
 (func (export "run") (param $len i32) (result i32)
   (local $i i32) (local $c i32)
   (block $end
     (loop $next
       (br_if $end (i32.ge_u (local.get $i) (local.get $len)))
       (local.set $c (i32.load8_u (local.get $i)))
       (if (i32.lt_u (i32.sub (local.get $c) (i32.const 97)) (i32.const 26))
         (then (i32.store8 (local.get $i) (i32.sub (local.get $c) (i32.const 32)))))
       (local.set $i (i32.add (local.get $i) (i32.const 1)))
       (br $next)))
   (local.get $len)))
