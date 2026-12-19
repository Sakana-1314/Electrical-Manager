import{T as re,W as pe,aZ as me,b1 as Pt,ab as Z,bL as ce,l as ne,o as g,t as y,O as we,q as U,bM as _t,Q as oe,e as Bt,f as Mt,x as xe,z as Wt,aa as ye,aX as Ce}from"./index-DLM3Hznh.js";import{c as M,r as p,p as Lt,j as ae,i as At,k as a,v as Ht,d as ve,e as Nt,f as Dt,t as X,w as ie,b as jt,F as Vt,n as Kt,x as Ut}from"./vendor-vue-Di_EGS4a.js";import{c as Xt,a as ue}from"./cssr-CzuKY51D.js";import{d as qt,V as Ie,N as Yt}from"./Popover-Cxng3KgY.js";import{N as Gt}from"./Input-BpjbVnAw.js";import{N as fe}from"./Tag-D866j10i.js";import{i as Qt}from"./light-Bfj46zCV.js";function Re(e){return e&-e}class Fe{constructor(i,s){this.l=i,this.min=s;const d=new Array(i+1);for(let c=0;c<i+1;++c)d[c]=0;this.ft=d}add(i,s){if(s===0)return;const{l:d,ft:c}=this;for(i+=1;i<=d;)c[i]+=s,i+=Re(i)}get(i){return this.sum(i+1)-this.sum(i)}sum(i){if(i===void 0&&(i=this.l),i<=0)return 0;const{ft:s,min:d,l:c}=this;if(i>c)throw new Error("[FinweckTree.sum]: `i` is larger than length.");let u=i*d;for(;i>0;)u+=s[i],i-=Re(i);return u}getBound(i){let s=0,d=this.l;for(;d>s;){const c=Math.floor((s+d)/2),u=this.sum(c);if(u>i){d=c;continue}else if(u<i){if(s===c)return this.sum(s+1)<=i?s+1:c;s=c}else return c}return s}}let le;function Zt(){return typeof document>"u"?!1:(le===void 0&&("matchMedia"in window?le=window.matchMedia("(pointer:coarse)").matches:le=!1),le)}let he;function Te(){return typeof document>"u"?1:(he===void 0&&(he="chrome"in window?window.devicePixelRatio:1),he)}const $e="VVirtualListXScroll";function Jt({columnsRef:e,renderColRef:i,renderItemWithColsRef:s}){const d=p(0),c=p(0),u=M(()=>{const f=e.value;if(f.length===0)return null;const b=new Fe(f.length,0);return f.forEach((w,z)=>{b.add(z,w.width)}),b}),R=re(()=>{const f=u.value;return f!==null?Math.max(f.getBound(c.value)-1,0):0}),l=f=>{const b=u.value;return b!==null?b.sum(f):0},h=re(()=>{const f=u.value;return f!==null?Math.min(f.getBound(c.value+d.value)+1,e.value.length-1):0});return Lt($e,{startIndexRef:R,endIndexRef:h,columnsRef:e,renderColRef:i,renderItemWithColsRef:s,getLeft:l}),{listWidthRef:d,scrollLeftRef:c}}const Se=ae({name:"VirtualListRow",props:{index:{type:Number,required:!0},item:{type:Object,required:!0}},setup(){const{startIndexRef:e,endIndexRef:i,columnsRef:s,getLeft:d,renderColRef:c,renderItemWithColsRef:u}=At($e);return{startIndex:e,endIndex:i,columns:s,renderCol:c,renderItemWithCols:u,getLeft:d}},render(){const{startIndex:e,endIndex:i,columns:s,renderCol:d,renderItemWithCols:c,getLeft:u,item:R}=this;if(c!=null)return c({itemIndex:this.index,startColIndex:e,endColIndex:i,allColumns:s,item:R,getLeft:u});if(d!=null){const l=[];for(let h=e;h<=i;++h){const f=s[h];l.push(d({column:f,left:u(h),item:R}))}return l}return null}}),en=ue(".v-vl",{maxHeight:"inherit",height:"100%",overflow:"auto",minWidth:"1px"},[ue("&:not(.v-vl--show-scrollbar)",{scrollbarWidth:"none"},[ue("&::-webkit-scrollbar, &::-webkit-scrollbar-track-piece, &::-webkit-scrollbar-thumb",{width:0,height:0,display:"none"})])]),un=ae({name:"VirtualList",inheritAttrs:!1,props:{showScrollbar:{type:Boolean,default:!0},columns:{type:Array,default:()=>[]},renderCol:Function,renderItemWithCols:Function,items:{type:Array,default:()=>[]},itemSize:{type:Number,required:!0},itemResizable:Boolean,itemsStyle:[String,Object],visibleItemsTag:{type:[String,Object],default:"div"},visibleItemsProps:Object,ignoreItemResize:Boolean,onScroll:Function,onWheel:Function,onResize:Function,defaultScrollKey:[Number,String],defaultScrollIndex:Number,keyField:{type:String,default:"key"},paddingTop:{type:[Number,String],default:0},paddingBottom:{type:[Number,String],default:0}},setup(e){const i=Pt();en.mount({id:"vueuc/virtual-list",head:!0,anchorMetaName:Xt,ssr:i}),ve(()=>{const{defaultScrollIndex:n,defaultScrollKey:r}=e;n!=null?_({index:n}):r!=null&&_({key:r})});let s=!1,d=!1;Nt(()=>{if(s=!1,!d){d=!0;return}_({top:F.value,left:R.value})}),Dt(()=>{s=!0,d||(d=!0)});const c=re(()=>{if(e.renderCol==null&&e.renderItemWithCols==null||e.columns.length===0)return;let n=0;return e.columns.forEach(r=>{n+=r.width}),n}),u=M(()=>{const n=new Map,{keyField:r}=e;return e.items.forEach((v,x)=>{n.set(v[r],x)}),n}),{scrollLeftRef:R,listWidthRef:l}=Jt({columnsRef:X(e,"columns"),renderColRef:X(e,"renderCol"),renderItemWithColsRef:X(e,"renderItemWithCols")}),h=p(null),f=p(void 0),b=new Map,w=M(()=>{const{items:n,itemSize:r,keyField:v}=e,x=new Fe(n.length,r);return n.forEach((C,T)=>{const m=C[v],S=b.get(m);S!==void 0&&x.add(T,S)}),x}),z=p(0),F=p(0),O=re(()=>Math.max(w.value.getBound(F.value-me(e.paddingTop))-1,0)),P=M(()=>{const{value:n}=f;if(n===void 0)return[];const{items:r,itemSize:v}=e,x=O.value,C=Math.min(x+Math.ceil(n/v+1),r.length-1),T=[];for(let m=x;m<=C;++m)T.push(r[m]);return T}),_=(n,r)=>{if(typeof n=="number"){W(n,r,"auto");return}const{left:v,top:x,index:C,key:T,position:m,behavior:S,debounce:k=!0}=n;if(v!==void 0||x!==void 0)W(v,x,S);else if(C!==void 0)B(C,S,k);else if(T!==void 0){const G=u.value.get(T);G!==void 0&&B(G,S,k)}else m==="bottom"?W(0,Number.MAX_SAFE_INTEGER,S):m==="top"&&W(0,0,S)};let $,E=null;function B(n,r,v){const{value:x}=w,C=x.sum(n)+me(e.paddingTop);if(!v)h.value.scrollTo({left:0,top:C,behavior:r});else{$=n,E!==null&&window.clearTimeout(E),E=window.setTimeout(()=>{$=void 0,E=null},16);const{scrollTop:T,offsetHeight:m}=h.value;if(C>T){const S=x.get(n);C+S<=T+m||h.value.scrollTo({left:0,top:C+S-m,behavior:r})}else h.value.scrollTo({left:0,top:C,behavior:r})}}function W(n,r,v){h.value.scrollTo({left:n,top:r,behavior:v})}function N(n,r){var v,x,C;if(s||e.ignoreItemResize||V(r.target))return;const{value:T}=w,m=u.value.get(n),S=T.get(m),k=(C=(x=(v=r.borderBoxSize)===null||v===void 0?void 0:v[0])===null||x===void 0?void 0:x.blockSize)!==null&&C!==void 0?C:r.contentRect.height;if(k===S)return;k-e.itemSize===0?b.delete(n):b.set(n,k-e.itemSize);const A=k-S;if(A===0)return;T.add(m,A);const H=h.value;if(H!=null){if($===void 0){const Q=T.sum(m);H.scrollTop>Q&&H.scrollBy(0,A)}else if(m<$)H.scrollBy(0,A);else if(m===$){const Q=T.sum(m);k+Q>H.scrollTop+H.offsetHeight&&H.scrollBy(0,A)}j()}z.value++}const L=!Zt();let D=!1;function q(n){var r;(r=e.onScroll)===null||r===void 0||r.call(e,n),(!L||!D)&&j()}function Y(n){var r;if((r=e.onWheel)===null||r===void 0||r.call(e,n),L){const v=h.value;if(v!=null){if(n.deltaX===0&&(v.scrollTop===0&&n.deltaY<=0||v.scrollTop+v.offsetHeight>=v.scrollHeight&&n.deltaY>=0))return;n.preventDefault(),v.scrollTop+=n.deltaY/Te(),v.scrollLeft+=n.deltaX/Te(),j(),D=!0,qt(()=>{D=!1})}}}function J(n){if(s||V(n.target))return;if(e.renderCol==null&&e.renderItemWithCols==null){if(n.contentRect.height===f.value)return}else if(n.contentRect.height===f.value&&n.contentRect.width===l.value)return;f.value=n.contentRect.height,l.value=n.contentRect.width;const{onResize:r}=e;r!==void 0&&r(n)}function j(){const{value:n}=h;n!=null&&(F.value=n.scrollTop,R.value=n.scrollLeft)}function V(n){let r=n;for(;r!==null;){if(r.style.display==="none")return!0;r=r.parentElement}return!1}return{listHeight:f,listStyle:{overflow:"auto"},keyToIndex:u,itemsStyle:M(()=>{const{itemResizable:n}=e,r=Z(w.value.sum());return z.value,[e.itemsStyle,{boxSizing:"content-box",width:Z(c.value),height:n?"":r,minHeight:n?r:"",paddingTop:Z(e.paddingTop),paddingBottom:Z(e.paddingBottom)}]}),visibleItemsStyle:M(()=>(z.value,{transform:`translateY(${Z(w.value.sum(O.value))})`})),viewportItems:P,listElRef:h,itemsElRef:p(null),scrollTo:_,handleListResize:J,handleListScroll:q,handleListWheel:Y,handleItemResize:N}},render(){const{itemResizable:e,keyField:i,keyToIndex:s,visibleItemsTag:d}=this;return a(pe,{onResize:this.handleListResize},{default:()=>{var c,u;return a("div",Ht(this.$attrs,{class:["v-vl",this.showScrollbar&&"v-vl--show-scrollbar"],onScroll:this.handleListScroll,onWheel:this.handleListWheel,ref:"listElRef"}),[this.items.length!==0?a("div",{ref:"itemsElRef",class:"v-vl-items",style:this.itemsStyle},[a(d,Object.assign({class:"v-vl-visible-items",style:this.visibleItemsStyle},this.visibleItemsProps),{default:()=>{const{renderCol:R,renderItemWithCols:l}=this;return this.viewportItems.map(h=>{const f=h[i],b=s.get(f),w=R!=null?a(Se,{index:b,item:h}):void 0,z=l!=null?a(Se,{index:b,item:h}):void 0,F=this.$slots.default({item:h,renderedCols:w,renderedItemWithCols:z,index:b})[0];return e?a(pe,{key:f,onResize:O=>this.handleItemResize(f,O)},{default:()=>F}):(F.key=f,F)})}})]):(u=(c=this.$slots).empty)===null||u===void 0?void 0:u.call(c)])}})}});function tn(e,i){i&&(ve(()=>{const{value:s}=e;s&&ce.registerHandler(s,i)}),ie(e,(s,d)=>{d&&ce.unregisterHandler(d)},{deep:!1}),jt(()=>{const{value:s}=e;s&&ce.unregisterHandler(s)}))}function ze(e){switch(typeof e){case"string":return e||void 0;case"number":return String(e);default:return}}const fn=ae({props:{onFocus:Function,onBlur:Function},setup(e){return()=>a("div",{style:"width: 0; height: 0",tabindex:0,onFocus:e.onFocus,onBlur:e.onBlur})}}),nn=ne([g("base-selection",`
 --n-padding-single: var(--n-padding-single-top) var(--n-padding-single-right) var(--n-padding-single-bottom) var(--n-padding-single-left);
 --n-padding-multiple: var(--n-padding-multiple-top) var(--n-padding-multiple-right) var(--n-padding-multiple-bottom) var(--n-padding-multiple-left);
 position: relative;
 z-index: auto;
 box-shadow: none;
 width: 100%;
 max-width: 100%;
 display: inline-block;
 vertical-align: bottom;
 border-radius: var(--n-border-radius);
 min-height: var(--n-height);
 line-height: 1.5;
 font-size: var(--n-font-size);
 `,[g("base-loading",`
 color: var(--n-loading-color);
 `),g("base-selection-tags","min-height: var(--n-height);"),y("border, state-border",`
 position: absolute;
 left: 0;
 right: 0;
 top: 0;
 bottom: 0;
 pointer-events: none;
 border: var(--n-border);
 border-radius: inherit;
 transition:
 box-shadow .3s var(--n-bezier),
 border-color .3s var(--n-bezier);
 `),y("state-border",`
 z-index: 1;
 border-color: #0000;
 `),g("base-suffix",`
 cursor: pointer;
 position: absolute;
 top: 50%;
 transform: translateY(-50%);
 right: 10px;
 `,[y("arrow",`
 font-size: var(--n-arrow-size);
 color: var(--n-arrow-color);
 transition: color .3s var(--n-bezier);
 `)]),g("base-selection-overlay",`
 display: flex;
 align-items: center;
 white-space: nowrap;
 pointer-events: none;
 position: absolute;
 top: 0;
 right: 0;
 bottom: 0;
 left: 0;
 padding: var(--n-padding-single);
 transition: color .3s var(--n-bezier);
 `,[y("wrapper",`
 flex-basis: 0;
 flex-grow: 1;
 overflow: hidden;
 text-overflow: ellipsis;
 `)]),g("base-selection-placeholder",`
 color: var(--n-placeholder-color);
 `,[y("inner",`
 max-width: 100%;
 overflow: hidden;
 `)]),g("base-selection-tags",`
 cursor: pointer;
 outline: none;
 box-sizing: border-box;
 position: relative;
 z-index: auto;
 display: flex;
 padding: var(--n-padding-multiple);
 flex-wrap: wrap;
 align-items: center;
 width: 100%;
 vertical-align: bottom;
 background-color: var(--n-color);
 border-radius: inherit;
 transition:
 color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 `),g("base-selection-label",`
 height: var(--n-height);
 display: inline-flex;
 width: 100%;
 vertical-align: bottom;
 cursor: pointer;
 outline: none;
 z-index: auto;
 box-sizing: border-box;
 position: relative;
 transition:
 color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 border-radius: inherit;
 background-color: var(--n-color);
 align-items: center;
 `,[g("base-selection-input",`
 font-size: inherit;
 line-height: inherit;
 outline: none;
 cursor: pointer;
 box-sizing: border-box;
 border:none;
 width: 100%;
 padding: var(--n-padding-single);
 background-color: #0000;
 color: var(--n-text-color);
 transition: color .3s var(--n-bezier);
 caret-color: var(--n-caret-color);
 `,[y("content",`
 text-overflow: ellipsis;
 overflow: hidden;
 white-space: nowrap; 
 `)]),y("render-label",`
 color: var(--n-text-color);
 `)]),we("disabled",[ne("&:hover",[y("state-border",`
 box-shadow: var(--n-box-shadow-hover);
 border: var(--n-border-hover);
 `)]),U("focus",[y("state-border",`
 box-shadow: var(--n-box-shadow-focus);
 border: var(--n-border-focus);
 `)]),U("active",[y("state-border",`
 box-shadow: var(--n-box-shadow-active);
 border: var(--n-border-active);
 `),g("base-selection-label","background-color: var(--n-color-active);"),g("base-selection-tags","background-color: var(--n-color-active);")])]),U("disabled","cursor: not-allowed;",[y("arrow",`
 color: var(--n-arrow-color-disabled);
 `),g("base-selection-label",`
 cursor: not-allowed;
 background-color: var(--n-color-disabled);
 `,[g("base-selection-input",`
 cursor: not-allowed;
 color: var(--n-text-color-disabled);
 `),y("render-label",`
 color: var(--n-text-color-disabled);
 `)]),g("base-selection-tags",`
 cursor: not-allowed;
 background-color: var(--n-color-disabled);
 `),g("base-selection-placeholder",`
 cursor: not-allowed;
 color: var(--n-placeholder-color-disabled);
 `)]),g("base-selection-input-tag",`
 height: calc(var(--n-height) - 6px);
 line-height: calc(var(--n-height) - 6px);
 outline: none;
 display: none;
 position: relative;
 margin-bottom: 3px;
 max-width: 100%;
 vertical-align: bottom;
 `,[y("input",`
 font-size: inherit;
 font-family: inherit;
 min-width: 1px;
 padding: 0;
 background-color: #0000;
 outline: none;
 border: none;
 max-width: 100%;
 overflow: hidden;
 width: 1em;
 line-height: inherit;
 cursor: pointer;
 color: var(--n-text-color);
 caret-color: var(--n-caret-color);
 `),y("mirror",`
 position: absolute;
 left: 0;
 top: 0;
 white-space: pre;
 visibility: hidden;
 user-select: none;
 -webkit-user-select: none;
 opacity: 0;
 `)]),["warning","error"].map(e=>U(`${e}-status`,[y("state-border",`border: var(--n-border-${e});`),we("disabled",[ne("&:hover",[y("state-border",`
 box-shadow: var(--n-box-shadow-hover-${e});
 border: var(--n-border-hover-${e});
 `)]),U("active",[y("state-border",`
 box-shadow: var(--n-box-shadow-active-${e});
 border: var(--n-border-active-${e});
 `),g("base-selection-label",`background-color: var(--n-color-active-${e});`),g("base-selection-tags",`background-color: var(--n-color-active-${e});`)]),U("focus",[y("state-border",`
 box-shadow: var(--n-box-shadow-focus-${e});
 border: var(--n-border-focus-${e});
 `)])])]))]),g("base-selection-popover",`
 margin-bottom: -3px;
 display: flex;
 flex-wrap: wrap;
 margin-right: -8px;
 `),g("base-selection-tag-wrapper",`
 max-width: 100%;
 display: inline-flex;
 padding: 0 7px 3px 0;
 `,[ne("&:last-child","padding-right: 0;"),g("tag",`
 font-size: 14px;
 max-width: 100%;
 `,[y("content",`
 line-height: 1.25;
 text-overflow: ellipsis;
 overflow: hidden;
 `)])])]),hn=ae({name:"InternalSelection",props:Object.assign(Object.assign({},xe.props),{clsPrefix:{type:String,required:!0},bordered:{type:Boolean,default:void 0},active:Boolean,pattern:{type:String,default:""},placeholder:String,selectedOption:{type:Object,default:null},selectedOptions:{type:Array,default:null},labelField:{type:String,default:"label"},valueField:{type:String,default:"value"},multiple:Boolean,filterable:Boolean,clearable:Boolean,disabled:Boolean,size:{type:String,default:"medium"},loading:Boolean,autofocus:Boolean,showArrow:{type:Boolean,default:!0},inputProps:Object,focused:Boolean,renderTag:Function,onKeydown:Function,onClick:Function,onBlur:Function,onFocus:Function,onDeleteOption:Function,maxTagCount:[String,Number],ellipsisTagPopoverProps:Object,onClear:Function,onPatternInput:Function,onPatternFocus:Function,onPatternBlur:Function,renderLabel:Function,status:String,inlineThemeDisabled:Boolean,ignoreComposition:{type:Boolean,default:!0},onResize:Function}),setup(e){const{mergedClsPrefixRef:i,mergedRtlRef:s}=Bt(e),d=Mt("InternalSelection",s,i),c=p(null),u=p(null),R=p(null),l=p(null),h=p(null),f=p(null),b=p(null),w=p(null),z=p(null),F=p(null),O=p(!1),P=p(!1),_=p(!1),$=xe("InternalSelection","-internal-selection",nn,Qt,e,X(e,"clsPrefix")),E=M(()=>e.clearable&&!e.disabled&&(_.value||e.active)),B=M(()=>e.selectedOption?e.renderTag?e.renderTag({option:e.selectedOption,handleClose:()=>{}}):e.renderLabel?e.renderLabel(e.selectedOption,!0):oe(e.selectedOption[e.labelField],e.selectedOption,!0):e.placeholder),W=M(()=>{const t=e.selectedOption;if(t)return t[e.labelField]}),N=M(()=>e.multiple?!!(Array.isArray(e.selectedOptions)&&e.selectedOptions.length):e.selectedOption!==null);function L(){var t;const{value:o}=c;if(o){const{value:I}=u;I&&(I.style.width=`${o.offsetWidth}px`,e.maxTagCount!=="responsive"&&((t=z.value)===null||t===void 0||t.sync({showAllItemsBeforeCalculate:!1})))}}function D(){const{value:t}=F;t&&(t.style.display="none")}function q(){const{value:t}=F;t&&(t.style.display="inline-block")}ie(X(e,"active"),t=>{t||D()}),ie(X(e,"pattern"),()=>{e.multiple&&Ut(L)});function Y(t){const{onFocus:o}=e;o&&o(t)}function J(t){const{onBlur:o}=e;o&&o(t)}function j(t){const{onDeleteOption:o}=e;o&&o(t)}function V(t){const{onClear:o}=e;o&&o(t)}function n(t){const{onPatternInput:o}=e;o&&o(t)}function r(t){var o;(!t.relatedTarget||!(!((o=R.value)===null||o===void 0)&&o.contains(t.relatedTarget)))&&Y(t)}function v(t){var o;!((o=R.value)===null||o===void 0)&&o.contains(t.relatedTarget)||J(t)}function x(t){V(t)}function C(){_.value=!0}function T(){_.value=!1}function m(t){!e.active||!e.filterable||t.target!==u.value&&t.preventDefault()}function S(t){j(t)}const k=p(!1);function G(t){if(t.key==="Backspace"&&!k.value&&!e.pattern.length){const{selectedOptions:o}=e;o?.length&&S(o[o.length-1])}}let A=null;function H(t){const{value:o}=c;if(o){const I=t.target.value;o.textContent=I,L()}e.ignoreComposition&&k.value?A=t:n(t)}function Q(){k.value=!0}function Ee(){k.value=!1,e.ignoreComposition&&n(A),A=null}function ke(t){var o;P.value=!0,(o=e.onPatternFocus)===null||o===void 0||o.call(e,t)}function Oe(t){var o;P.value=!1,(o=e.onPatternBlur)===null||o===void 0||o.call(e,t)}function Pe(){var t,o;if(e.filterable)P.value=!1,(t=f.value)===null||t===void 0||t.blur(),(o=u.value)===null||o===void 0||o.blur();else if(e.multiple){const{value:I}=l;I?.blur()}else{const{value:I}=h;I?.blur()}}function _e(){var t,o,I;e.filterable?(P.value=!1,(t=f.value)===null||t===void 0||t.focus()):e.multiple?(o=l.value)===null||o===void 0||o.focus():(I=h.value)===null||I===void 0||I.focus()}function Be(){const{value:t}=u;t&&(q(),t.focus())}function Me(){const{value:t}=u;t&&t.blur()}function We(t){const{value:o}=b;o&&o.setTextContent(`+${t}`)}function Le(){const{value:t}=w;return t}function Ae(){return u.value}let se=null;function de(){se!==null&&window.clearTimeout(se)}function He(){e.active||(de(),se=window.setTimeout(()=>{N.value&&(O.value=!0)},100))}function Ne(){de()}function De(t){t||(de(),O.value=!1)}ie(N,t=>{t||(O.value=!1)}),ve(()=>{Kt(()=>{const t=f.value;t&&(e.disabled?t.removeAttribute("tabindex"):t.tabIndex=P.value?-1:0)})}),tn(R,e.onResize);const{inlineThemeDisabled:be}=e,ge=M(()=>{const{size:t}=e,{common:{cubicBezierEaseInOut:o},self:{fontWeight:I,borderRadius:je,color:Ve,placeholderColor:Ke,textColor:Ue,paddingSingle:Xe,paddingMultiple:qe,caretColor:Ye,colorDisabled:Ge,textColorDisabled:Qe,placeholderColorDisabled:Ze,colorActive:Je,boxShadowFocus:et,boxShadowActive:tt,boxShadowHover:nt,border:ot,borderFocus:lt,borderHover:it,borderActive:rt,arrowColor:at,arrowColorDisabled:st,loadingColor:dt,colorActiveWarning:ct,boxShadowFocusWarning:ut,boxShadowActiveWarning:ft,boxShadowHoverWarning:ht,borderWarning:vt,borderFocusWarning:bt,borderHoverWarning:gt,borderActiveWarning:pt,colorActiveError:mt,boxShadowFocusError:wt,boxShadowActiveError:xt,boxShadowHoverError:yt,borderError:Ct,borderFocusError:It,borderHoverError:Rt,borderActiveError:Tt,clearColor:St,clearColorHover:zt,clearColorPressed:Ft,clearSize:$t,arrowSize:Et,[ye("height",t)]:kt,[ye("fontSize",t)]:Ot}}=$.value,ee=Ce(Xe),te=Ce(qe);return{"--n-bezier":o,"--n-border":ot,"--n-border-active":rt,"--n-border-focus":lt,"--n-border-hover":it,"--n-border-radius":je,"--n-box-shadow-active":tt,"--n-box-shadow-focus":et,"--n-box-shadow-hover":nt,"--n-caret-color":Ye,"--n-color":Ve,"--n-color-active":Je,"--n-color-disabled":Ge,"--n-font-size":Ot,"--n-height":kt,"--n-padding-single-top":ee.top,"--n-padding-multiple-top":te.top,"--n-padding-single-right":ee.right,"--n-padding-multiple-right":te.right,"--n-padding-single-left":ee.left,"--n-padding-multiple-left":te.left,"--n-padding-single-bottom":ee.bottom,"--n-padding-multiple-bottom":te.bottom,"--n-placeholder-color":Ke,"--n-placeholder-color-disabled":Ze,"--n-text-color":Ue,"--n-text-color-disabled":Qe,"--n-arrow-color":at,"--n-arrow-color-disabled":st,"--n-loading-color":dt,"--n-color-active-warning":ct,"--n-box-shadow-focus-warning":ut,"--n-box-shadow-active-warning":ft,"--n-box-shadow-hover-warning":ht,"--n-border-warning":vt,"--n-border-focus-warning":bt,"--n-border-hover-warning":gt,"--n-border-active-warning":pt,"--n-color-active-error":mt,"--n-box-shadow-focus-error":wt,"--n-box-shadow-active-error":xt,"--n-box-shadow-hover-error":yt,"--n-border-error":Ct,"--n-border-focus-error":It,"--n-border-hover-error":Rt,"--n-border-active-error":Tt,"--n-clear-size":$t,"--n-clear-color":St,"--n-clear-color-hover":zt,"--n-clear-color-pressed":Ft,"--n-arrow-size":Et,"--n-font-weight":I}}),K=be?Wt("internal-selection",M(()=>e.size[0]),ge,e):void 0;return{mergedTheme:$,mergedClearable:E,mergedClsPrefix:i,rtlEnabled:d,patternInputFocused:P,filterablePlaceholder:B,label:W,selected:N,showTagsPanel:O,isComposing:k,counterRef:b,counterWrapperRef:w,patternInputMirrorRef:c,patternInputRef:u,selfRef:R,multipleElRef:l,singleElRef:h,patternInputWrapperRef:f,overflowRef:z,inputTagElRef:F,handleMouseDown:m,handleFocusin:r,handleClear:x,handleMouseEnter:C,handleMouseLeave:T,handleDeleteOption:S,handlePatternKeyDown:G,handlePatternInputInput:H,handlePatternInputBlur:Oe,handlePatternInputFocus:ke,handleMouseEnterCounter:He,handleMouseLeaveCounter:Ne,handleFocusout:v,handleCompositionEnd:Ee,handleCompositionStart:Q,onPopoverUpdateShow:De,focus:_e,focusInput:Be,blur:Pe,blurInput:Me,updateCounter:We,getCounter:Le,getTail:Ae,renderLabel:e.renderLabel,cssVars:be?void 0:ge,themeClass:K?.themeClass,onRender:K?.onRender}},render(){const{status:e,multiple:i,size:s,disabled:d,filterable:c,maxTagCount:u,bordered:R,clsPrefix:l,ellipsisTagPopoverProps:h,onRender:f,renderTag:b,renderLabel:w}=this;f?.();const z=u==="responsive",F=typeof u=="number",O=z||F,P=a(_t,null,{default:()=>a(Gt,{clsPrefix:l,loading:this.loading,showArrow:this.showArrow,showClear:this.mergedClearable&&this.selected,onClear:this.handleClear},{default:()=>{var $,E;return(E=($=this.$slots).arrow)===null||E===void 0?void 0:E.call($)}})});let _;if(i){const{labelField:$}=this,E=n=>a("div",{class:`${l}-base-selection-tag-wrapper`,key:n.value},b?b({option:n,handleClose:()=>{this.handleDeleteOption(n)}}):a(fe,{size:s,closable:!n.disabled,disabled:d,onClose:()=>{this.handleDeleteOption(n)},internalCloseIsButtonTag:!1,internalCloseFocusable:!1},{default:()=>w?w(n,!0):oe(n[$],n,!0)})),B=()=>(F?this.selectedOptions.slice(0,u):this.selectedOptions).map(E),W=c?a("div",{class:`${l}-base-selection-input-tag`,ref:"inputTagElRef",key:"__input-tag__"},a("input",Object.assign({},this.inputProps,{ref:"patternInputRef",tabindex:-1,disabled:d,value:this.pattern,autofocus:this.autofocus,class:`${l}-base-selection-input-tag__input`,onBlur:this.handlePatternInputBlur,onFocus:this.handlePatternInputFocus,onKeydown:this.handlePatternKeyDown,onInput:this.handlePatternInputInput,onCompositionstart:this.handleCompositionStart,onCompositionend:this.handleCompositionEnd})),a("span",{ref:"patternInputMirrorRef",class:`${l}-base-selection-input-tag__mirror`},this.pattern)):null,N=z?()=>a("div",{class:`${l}-base-selection-tag-wrapper`,ref:"counterWrapperRef"},a(fe,{size:s,ref:"counterRef",onMouseenter:this.handleMouseEnterCounter,onMouseleave:this.handleMouseLeaveCounter,disabled:d})):void 0;let L;if(F){const n=this.selectedOptions.length-u;n>0&&(L=a("div",{class:`${l}-base-selection-tag-wrapper`,key:"__counter__"},a(fe,{size:s,ref:"counterRef",onMouseenter:this.handleMouseEnterCounter,disabled:d},{default:()=>`+${n}`})))}const D=z?c?a(Ie,{ref:"overflowRef",updateCounter:this.updateCounter,getCounter:this.getCounter,getTail:this.getTail,style:{width:"100%",display:"flex",overflow:"hidden"}},{default:B,counter:N,tail:()=>W}):a(Ie,{ref:"overflowRef",updateCounter:this.updateCounter,getCounter:this.getCounter,style:{width:"100%",display:"flex",overflow:"hidden"}},{default:B,counter:N}):F&&L?B().concat(L):B(),q=O?()=>a("div",{class:`${l}-base-selection-popover`},z?B():this.selectedOptions.map(E)):void 0,Y=O?Object.assign({show:this.showTagsPanel,trigger:"hover",overlap:!0,placement:"top",width:"trigger",onUpdateShow:this.onPopoverUpdateShow,theme:this.mergedTheme.peers.Popover,themeOverrides:this.mergedTheme.peerOverrides.Popover},h):null,j=(this.selected?!1:this.active?!this.pattern&&!this.isComposing:!0)?a("div",{class:`${l}-base-selection-placeholder ${l}-base-selection-overlay`},a("div",{class:`${l}-base-selection-placeholder__inner`},this.placeholder)):null,V=c?a("div",{ref:"patternInputWrapperRef",class:`${l}-base-selection-tags`},D,z?null:W,P):a("div",{ref:"multipleElRef",class:`${l}-base-selection-tags`,tabindex:d?void 0:0},D,P);_=a(Vt,null,O?a(Yt,Object.assign({},Y,{scrollable:!0,style:"max-height: calc(var(--v-target-height) * 6.6);"}),{trigger:()=>V,default:q}):V,j)}else if(c){const $=this.pattern||this.isComposing,E=this.active?!$:!this.selected,B=this.active?!1:this.selected;_=a("div",{ref:"patternInputWrapperRef",class:`${l}-base-selection-label`,title:this.patternInputFocused?void 0:ze(this.label)},a("input",Object.assign({},this.inputProps,{ref:"patternInputRef",class:`${l}-base-selection-input`,value:this.active?this.pattern:"",placeholder:"",readonly:d,disabled:d,tabindex:-1,autofocus:this.autofocus,onFocus:this.handlePatternInputFocus,onBlur:this.handlePatternInputBlur,onInput:this.handlePatternInputInput,onCompositionstart:this.handleCompositionStart,onCompositionend:this.handleCompositionEnd})),B?a("div",{class:`${l}-base-selection-label__render-label ${l}-base-selection-overlay`,key:"input"},a("div",{class:`${l}-base-selection-overlay__wrapper`},b?b({option:this.selectedOption,handleClose:()=>{}}):w?w(this.selectedOption,!0):oe(this.label,this.selectedOption,!0))):null,E?a("div",{class:`${l}-base-selection-placeholder ${l}-base-selection-overlay`,key:"placeholder"},a("div",{class:`${l}-base-selection-overlay__wrapper`},this.filterablePlaceholder)):null,P)}else _=a("div",{ref:"singleElRef",class:`${l}-base-selection-label`,tabindex:this.disabled?void 0:0},this.label!==void 0?a("div",{class:`${l}-base-selection-input`,title:ze(this.label),key:"input"},a("div",{class:`${l}-base-selection-input__content`},b?b({option:this.selectedOption,handleClose:()=>{}}):w?w(this.selectedOption,!0):oe(this.label,this.selectedOption,!0))):a("div",{class:`${l}-base-selection-placeholder ${l}-base-selection-overlay`,key:"placeholder"},a("div",{class:`${l}-base-selection-placeholder__inner`},this.placeholder)),P);return a("div",{ref:"selfRef",class:[`${l}-base-selection`,this.rtlEnabled&&`${l}-base-selection--rtl`,this.themeClass,e&&`${l}-base-selection--${e}-status`,{[`${l}-base-selection--active`]:this.active,[`${l}-base-selection--selected`]:this.selected||this.active&&this.pattern,[`${l}-base-selection--disabled`]:this.disabled,[`${l}-base-selection--multiple`]:this.multiple,[`${l}-base-selection--focus`]:this.focused}],style:this.cssVars,onClick:this.onClick,onMouseenter:this.handleMouseEnter,onMouseleave:this.handleMouseLeave,onKeydown:this.onKeydown,onFocusin:this.handleFocusin,onFocusout:this.handleFocusout,onMousedown:this.handleMouseDown},_,R?a("div",{class:`${l}-base-selection__border`}):null,R?a("div",{class:`${l}-base-selection__state-border`}):null)}});export{fn as F,hn as N,un as V,tn as u};
