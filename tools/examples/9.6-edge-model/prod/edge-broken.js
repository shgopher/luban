// 故意写坏的规则：漏了 export default，nginx -t 直接拒绝
function handle(r) {
    r.return(200, 'never deployed\n');
}
