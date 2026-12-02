var $n={sig:function(n){n=n.split("");n=n.reverse();n=n.slice(1);return n.join("")}};
function decipher(s){return $n.sig(s)}
