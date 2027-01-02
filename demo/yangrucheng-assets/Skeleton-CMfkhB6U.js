import{aq as N,K as j,o as p,t as E,at as H,g as O,z as w,an as V,aJ as b}from"./index-BaLn8N6p.js";import{j as A,k,v as F,F as K,c as y}from"./vendor-vue-CGxOap31.js";let S=!1;function L(){if(N&&window.CSS&&!S&&(S=!0,"registerProperty"in window?.CSS))try{CSS.registerProperty({name:"--n-color-start",syntax:"<color>",inherits:!1,initialValue:"#0000"}),CSS.registerProperty({name:"--n-color-end",syntax:"<color>",inherits:!1,initialValue:"#0000"})}catch{}}function T(e){const{heightSmall:i,heightMedium:n,heightLarge:s,borderRadius:a}=e;return{color:"#eee",colorEnd:"#ddd",borderRadius:a,heightSmall:i,heightMedium:n,heightLarge:s}}const $={common:j,self:T},q=p([E("skeleton",`
 height: 1em;
 width: 100%;
 transition:
 --n-color-start .3s var(--n-bezier),
 --n-color-end .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 animation: 2s skeleton-loading infinite cubic-bezier(0.36, 0, 0.64, 1);
 background-color: var(--n-color-start);
 `),p("@keyframes skeleton-loading",`
 0% {
 background: var(--n-color-start);
 }
 40% {
 background: var(--n-color-end);
 }
 80% {
 background: var(--n-color-start);
 }
 100% {
 background: var(--n-color-start);
 }
 `)]),I=Object.assign(Object.assign({},w.props),{text:Boolean,round:Boolean,circle:Boolean,height:[String,Number],width:[String,Number],size:String,repeat:{type:Number,default:1},animated:{type:Boolean,default:!0},sharp:{type:Boolean,default:!0}}),W=A({name:"Skeleton",inheritAttrs:!1,props:I,setup(e){L();const{mergedClsPrefixRef:i,mergedComponentPropsRef:n}=O(e),s=y(()=>{var r,t;return e.size||((t=(r=n?.value)===null||r===void 0?void 0:r.Skeleton)===null||t===void 0?void 0:t.size)}),a=w("Skeleton","-skeleton",q,$,e,i);return{mergedClsPrefix:i,style:y(()=>{var r,t;const g=a.value,{common:{cubicBezierEaseInOut:z}}=g,h=g.self,{color:x,colorEnd:C,borderRadius:P}=h;let l;const{circle:d,sharp:B,round:R,width:o,height:c,text:f,animated:_}=e,v=s.value;v!==void 0&&(l=h[V("height",v)]);const u=d?(r=o??c)!==null&&r!==void 0?r:l:o,m=(t=d?o??c:c)!==null&&t!==void 0?t:l;return{display:f?"inline-block":"",verticalAlign:f?"-0.125em":"",borderRadius:d?"50%":R?"4096px":B?"":P,width:typeof u=="number"?b(u):u,height:typeof m=="number"?b(m):m,animation:_?"":"none","--n-bezier":z,"--n-color-start":x,"--n-color-end":C}})}},render(){const{repeat:e,style:i,mergedClsPrefix:n,$attrs:s}=this,a=k("div",F({class:`${n}-skeleton`,style:i},s));return e>1?k(K,null,H(e,null).map(r=>[a,`
`])):a}});export{W as N};
