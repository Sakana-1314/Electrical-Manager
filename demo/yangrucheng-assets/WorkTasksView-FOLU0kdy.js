import{j as ae,k as o,c as _,aj as It,q as Pt,r as F,w as De,b as Mt,x as Be,t as Nt,S as xe,U as S,L as n,Q as te,V as v,W as A,h as re,Y as Ie,R as Pe,X as tt,F as Vt,G as Ft,d as jt,a4 as Wt,ab as Ee}from"./vendor-vue-CjMNOg5d.js";import{_ as Ot,a as Ut}from"./PersistentDataTable.vue_vue_type_script_setup_true_lang--wtfEYHK.js";import{j as At,x as rt,av as ot,aw as at,ax as nt,ay as lt,az as Et,w as Q,m as i,n as N,o as it,p as Ce,t as Me,Y as He,v as be,ap as qe,a0 as Ht,a1 as qt,ao as Gt,ar as Lt,as as Xt,y as ye,aA as we,aB as ke,$ as se,B as oe,e as st,u as Yt,_ as Ge}from"./index-DyRmw6fj.js";import{C as Kt}from"./ColumnVisibilityPicker-oOrY94CW.js";import{I as Qt}from"./ImageThumbnails-BLYJsSsW.js";import{s as Le,u as Jt}from"./useSubmitKey-LkIHnfIs.js";import{u as Zt,a as er,_ as tr}from"./useFormDiff-DHujWgsc.js";import{I as rr}from"./ImageUploader-vndhNO2l.js";import{a as Xe,d as Ye}from"./time-C-h7-CII.js";import{B as or,b as ar,d as nr,u as Ne}from"./Popover-Besms4Rc.js";import{u as lr}from"./get-ByUzACEX.js";import{s as ir,p as sr}from"./_common-C9P3vVHj.js";import{u as dr}from"./use-message-8HJUBVN0.js";import{u as ur}from"./composables-DoUBGMyc.js";import{N as cr,a as Y}from"./Grid-DC6PLwMy.js";import{a as K,_ as fr}from"./FormItem-D4ldMzgY.js";import{_ as ce}from"./Input-BC_A-qy0.js";import{N as Ke}from"./DatePicker-BSjKPc5z.js";import{N as gr}from"./InputNumber-CNuoWGUN.js";import{_ as Ve}from"./Select-DtCAi8Zm.js";import{t as _e,p as pr,g as hr}from"./table-DErZD7ZQ.js";import{u as mr}from"./usePagedTable-CTOois0K.js";import{c as vr}from"./tableRowNavigation-D1nTqGi5.js";import{f as de}from"./format-length-B-p6aW7q.js";import{N as br}from"./Tag-BzsYEoV5.js";import"./Checkbox-BuOf6IXd.js";import"./light-CIJS0XWt.js";import"./light-CbsTBRKz.js";import"./light-BOsk7iMT.js";import"./light-B_xbf19F.js";import"./light-f_rIj9vl.js";import"./light-Clr7hapN.js";import"./light-BV89ahnF.js";import"./light-CyUkLQV-.js";import"./Tooltip-DOuUueO8.js";import"./Dropdown-D93_mXyI.js";import"./Icon-Cht6Zi7A.js";import"./light-C4p8bKzo.js";import"./use-keyboard-By169U07.js";import"./get-slot-Bk_rJcZu.js";import"./Empty-DqaBvLpT.js";import"./use-locale-RFH_tm8H.js";import"./Forward-LRKHX7hY.js";import"./image-C-Q6fWFq.js";import"./Drawer-oK1Gr7dY.js";import"./light-BJMfIqQm.js";import"./files-Dl5m60Mb.js";import"./light-Sl9qVZh2.js";import"./light-CKTu_D_b.js";import"./Add-DAzX1FVj.js";import"./_common-5fSvgue4.js";function yr(e){const a="rgba(0, 0, 0, .85)",p="0 2px 8px 0 rgba(0, 0, 0, 0.12)",{railColor:w,primaryColor:d,baseColor:u,cardColor:f,modalColor:m,popoverColor:R,borderRadius:T,fontSize:$,opacityDisabled:D}=e;return Object.assign(Object.assign({},ir),{fontSize:$,markFontSize:$,railColor:w,railColorHover:w,fillColor:d,fillColorHover:d,opacityDisabled:D,handleColor:"#FFF",dotColor:f,dotColorModal:m,dotColorPopover:R,handleBoxShadow:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowHover:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowActive:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowFocus:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",indicatorColor:a,indicatorBoxShadow:p,indicatorTextColor:u,indicatorBorderRadius:T,dotBorder:`2px solid ${w}`,dotBorderActive:`2px solid ${d}`,dotBoxShadow:""})}const wr={common:At,self:yr},kr={success:o(lt,null),error:o(nt,null),warning:o(at,null),info:o(ot,null)},xr=ae({name:"ProgressCircle",props:{clsPrefix:{type:String,required:!0},status:{type:String,required:!0},strokeWidth:{type:Number,required:!0},fillColor:[String,Object],railColor:String,railStyle:[String,Object],percentage:{type:Number,default:0},offsetDegree:{type:Number,default:0},showIndicator:{type:Boolean,required:!0},indicatorTextColor:String,unit:String,viewBoxWidth:{type:Number,required:!0},gapDegree:{type:Number,required:!0},gapOffsetDegree:{type:Number,default:0}},setup(e,{slots:a}){const p=_(()=>{const u="gradient",{fillColor:f}=e;return typeof f=="object"?`${u}-${Et(JSON.stringify(f))}`:u});function w(u,f,m,R){const{gapDegree:T,viewBoxWidth:$,strokeWidth:D}=e,h=50,P=0,k=h,b=0,s=2*h,I=50+D/2,V=`M ${I},${I} m ${P},${k}
      a ${h},${h} 0 1 1 ${b},${-s}
      a ${h},${h} 0 1 1 ${-b},${s}`,O=Math.PI*2*h,j={stroke:R==="rail"?m:typeof e.fillColor=="object"?`url(#${p.value})`:m,strokeDasharray:`${Math.min(u,100)/100*(O-T)}px ${$*8}px`,strokeDashoffset:`-${T/2}px`,transformOrigin:f?"center":void 0,transform:f?`rotate(${f}deg)`:void 0};return{pathString:V,pathStyle:j}}const d=()=>{const u=typeof e.fillColor=="object",f=u?e.fillColor.stops[0]:"",m=u?e.fillColor.stops[1]:"";return u&&o("defs",null,o("linearGradient",{id:p.value,x1:"0%",y1:"100%",x2:"100%",y2:"0%"},o("stop",{offset:"0%","stop-color":f}),o("stop",{offset:"100%","stop-color":m})))};return()=>{const{fillColor:u,railColor:f,strokeWidth:m,offsetDegree:R,status:T,percentage:$,showIndicator:D,indicatorTextColor:h,unit:P,gapOffsetDegree:k,clsPrefix:b}=e,{pathString:s,pathStyle:I}=w(100,0,f,"rail"),{pathString:V,pathStyle:O}=w($,R,u,"fill"),j=100+m;return o("div",{class:`${b}-progress-content`,role:"none"},o("div",{class:`${b}-progress-graph`,"aria-hidden":!0},o("div",{class:`${b}-progress-graph-circle`,style:{transform:k?`rotate(${k}deg)`:void 0}},o("svg",{viewBox:`0 0 ${j} ${j}`},d(),o("g",null,o("path",{class:`${b}-progress-graph-circle-rail`,d:s,"stroke-width":m,"stroke-linecap":"round",fill:"none",style:I})),o("g",null,o("path",{class:[`${b}-progress-graph-circle-fill`,$===0&&`${b}-progress-graph-circle-fill--empty`],d:V,"stroke-width":m,"stroke-linecap":"round",fill:"none",style:O}))))),D?o("div",null,a.default?o("div",{class:`${b}-progress-custom-content`,role:"none"},a.default()):T!=="default"?o("div",{class:`${b}-progress-icon`,"aria-hidden":!0},o(rt,{clsPrefix:b},{default:()=>kr[T]})):o("div",{class:`${b}-progress-text`,style:{color:h},role:"none"},o("span",{class:`${b}-progress-text__percentage`},$),o("span",{class:`${b}-progress-text__unit`},P))):null)}}}),Cr={success:o(lt,null),error:o(nt,null),warning:o(at,null),info:o(ot,null)},Sr=ae({name:"ProgressLine",props:{clsPrefix:{type:String,required:!0},percentage:{type:Number,default:0},railColor:String,railStyle:[String,Object],fillColor:[String,Object],status:{type:String,required:!0},indicatorPlacement:{type:String,required:!0},indicatorTextColor:String,unit:{type:String,default:"%"},processing:{type:Boolean,required:!0},showIndicator:{type:Boolean,required:!0},height:[String,Number],railBorderRadius:[String,Number],fillBorderRadius:[String,Number]},setup(e,{slots:a}){const p=_(()=>de(e.height)),w=_(()=>{var f,m;return typeof e.fillColor=="object"?`linear-gradient(to right, ${(f=e.fillColor)===null||f===void 0?void 0:f.stops[0]} , ${(m=e.fillColor)===null||m===void 0?void 0:m.stops[1]})`:e.fillColor}),d=_(()=>e.railBorderRadius!==void 0?de(e.railBorderRadius):e.height!==void 0?de(e.height,{c:.5}):""),u=_(()=>e.fillBorderRadius!==void 0?de(e.fillBorderRadius):e.railBorderRadius!==void 0?de(e.railBorderRadius):e.height!==void 0?de(e.height,{c:.5}):"");return()=>{const{indicatorPlacement:f,railColor:m,railStyle:R,percentage:T,unit:$,indicatorTextColor:D,status:h,showIndicator:P,processing:k,clsPrefix:b}=e;return o("div",{class:`${b}-progress-content`,role:"none"},o("div",{class:`${b}-progress-graph`,"aria-hidden":!0},o("div",{class:[`${b}-progress-graph-line`,{[`${b}-progress-graph-line--indicator-${f}`]:!0}]},o("div",{class:`${b}-progress-graph-line-rail`,style:[{backgroundColor:m,height:p.value,borderRadius:d.value},R]},o("div",{class:[`${b}-progress-graph-line-fill`,k&&`${b}-progress-graph-line-fill--processing`],style:{maxWidth:`${e.percentage}%`,background:w.value,height:p.value,lineHeight:p.value,borderRadius:u.value}},f==="inside"?o("div",{class:`${b}-progress-graph-line-indicator`,style:{color:D}},a.default?a.default():`${T}${$}`):null)))),P&&f==="outside"?o("div",null,a.default?o("div",{class:`${b}-progress-custom-content`,style:{color:D},role:"none"},a.default()):h==="default"?o("div",{role:"none",class:`${b}-progress-icon ${b}-progress-icon--as-text`,style:{color:D}},T,$):o("div",{class:`${b}-progress-icon`,"aria-hidden":!0},o(rt,{clsPrefix:b},{default:()=>Cr[h]}))):null)}}});function Qe(e,a,p=100){return`m ${p/2} ${p/2-e} a ${e} ${e} 0 1 1 0 ${2*e} a ${e} ${e} 0 1 1 0 -${2*e}`}const $r=ae({name:"ProgressMultipleCircle",props:{clsPrefix:{type:String,required:!0},viewBoxWidth:{type:Number,required:!0},percentage:{type:Array,default:[0]},strokeWidth:{type:Number,required:!0},circleGap:{type:Number,required:!0},showIndicator:{type:Boolean,required:!0},fillColor:{type:Array,default:()=>[]},railColor:{type:Array,default:()=>[]},railStyle:{type:Array,default:()=>[]}},setup(e,{slots:a}){const p=_(()=>e.percentage.map((u,f)=>`${Math.PI*u/100*(e.viewBoxWidth/2-e.strokeWidth/2*(1+2*f)-e.circleGap*f)*2}, ${e.viewBoxWidth*8}`)),w=(d,u)=>{const f=e.fillColor[u],m=typeof f=="object"?f.stops[0]:"",R=typeof f=="object"?f.stops[1]:"";return typeof e.fillColor[u]=="object"&&o("linearGradient",{id:`gradient-${u}`,x1:"100%",y1:"0%",x2:"0%",y2:"100%"},o("stop",{offset:"0%","stop-color":m}),o("stop",{offset:"100%","stop-color":R}))};return()=>{const{viewBoxWidth:d,strokeWidth:u,circleGap:f,showIndicator:m,fillColor:R,railColor:T,railStyle:$,percentage:D,clsPrefix:h}=e;return o("div",{class:`${h}-progress-content`,role:"none"},o("div",{class:`${h}-progress-graph`,"aria-hidden":!0},o("div",{class:`${h}-progress-graph-circle`},o("svg",{viewBox:`0 0 ${d} ${d}`},o("defs",null,D.map((P,k)=>w(P,k))),D.map((P,k)=>o("g",{key:k},o("path",{class:`${h}-progress-graph-circle-rail`,d:Qe(d/2-u/2*(1+2*k)-f*k,u,d),"stroke-width":u,"stroke-linecap":"round",fill:"none",style:[{strokeDashoffset:0,stroke:T[k]},$[k]]}),o("path",{class:[`${h}-progress-graph-circle-fill`,P===0&&`${h}-progress-graph-circle-fill--empty`],d:Qe(d/2-u/2*(1+2*k)-f*k,u,d),"stroke-width":u,"stroke-linecap":"round",fill:"none",style:{strokeDasharray:p.value[k],strokeDashoffset:0,stroke:typeof R[k]=="object"?`url(#gradient-${k})`:R[k]}})))))),m&&a.default?o("div",null,o("div",{class:`${h}-progress-text`},a.default())):null)}}}),zr=Q([i("progress",{display:"inline-block"},[i("progress-icon",`
 color: var(--n-icon-color);
 transition: color .3s var(--n-bezier);
 `),N("line",`
 width: 100%;
 display: block;
 `,[i("progress-content",`
 display: flex;
 align-items: center;
 `,[i("progress-graph",{flex:1})]),i("progress-custom-content",{marginLeft:"14px"}),i("progress-icon",`
 width: 30px;
 padding-left: 14px;
 height: var(--n-icon-size-line);
 line-height: var(--n-icon-size-line);
 font-size: var(--n-icon-size-line);
 `,[N("as-text",`
 color: var(--n-text-color-line-outer);
 text-align: center;
 width: 40px;
 font-size: var(--n-font-size);
 padding-left: 4px;
 transition: color .3s var(--n-bezier);
 `)])]),N("circle, dashboard",{width:"120px"},[i("progress-custom-content",`
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 justify-content: center;
 `),i("progress-text",`
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 color: inherit;
 font-size: var(--n-font-size-circle);
 color: var(--n-text-color-circle);
 font-weight: var(--n-font-weight-circle);
 transition: color .3s var(--n-bezier);
 white-space: nowrap;
 `),i("progress-icon",`
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 color: var(--n-icon-color);
 font-size: var(--n-icon-size-circle);
 `)]),N("multiple-circle",`
 width: 200px;
 color: inherit;
 `,[i("progress-text",`
 font-weight: var(--n-font-weight-circle);
 color: var(--n-text-color-circle);
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 justify-content: center;
 transition: color .3s var(--n-bezier);
 `)]),i("progress-content",{position:"relative"}),i("progress-graph",{position:"relative"},[i("progress-graph-circle",[Q("svg",{verticalAlign:"bottom"}),i("progress-graph-circle-fill",`
 stroke: var(--n-fill-color);
 transition:
 opacity .3s var(--n-bezier),
 stroke .3s var(--n-bezier),
 stroke-dasharray .3s var(--n-bezier);
 `,[N("empty",{opacity:0})]),i("progress-graph-circle-rail",`
 transition: stroke .3s var(--n-bezier);
 overflow: hidden;
 stroke: var(--n-rail-color);
 `)]),i("progress-graph-line",[N("indicator-inside",[i("progress-graph-line-rail",`
 height: 16px;
 line-height: 16px;
 border-radius: 10px;
 `,[i("progress-graph-line-fill",`
 height: inherit;
 border-radius: 10px;
 `),i("progress-graph-line-indicator",`
 background: #0000;
 white-space: nowrap;
 text-align: right;
 margin-left: 14px;
 margin-right: 14px;
 height: inherit;
 font-size: 12px;
 color: var(--n-text-color-line-inner);
 transition: color .3s var(--n-bezier);
 `)])]),N("indicator-inside-label",`
 height: 16px;
 display: flex;
 align-items: center;
 `,[i("progress-graph-line-rail",`
 flex: 1;
 transition: background-color .3s var(--n-bezier);
 `),i("progress-graph-line-indicator",`
 background: var(--n-fill-color);
 font-size: 12px;
 transform: translateZ(0);
 display: flex;
 vertical-align: middle;
 height: 16px;
 line-height: 16px;
 padding: 0 10px;
 border-radius: 10px;
 position: absolute;
 white-space: nowrap;
 color: var(--n-text-color-line-inner);
 transition:
 right .2s var(--n-bezier),
 color .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 `)]),i("progress-graph-line-rail",`
 position: relative;
 overflow: hidden;
 height: var(--n-rail-height);
 border-radius: 5px;
 background-color: var(--n-rail-color);
 transition: background-color .3s var(--n-bezier);
 `,[i("progress-graph-line-fill",`
 background: var(--n-fill-color);
 position: relative;
 border-radius: 5px;
 height: inherit;
 width: 100%;
 max-width: 0%;
 transition:
 background-color .3s var(--n-bezier),
 max-width .2s var(--n-bezier);
 `,[N("processing",[Q("&::after",`
 content: "";
 background-image: var(--n-line-bg-processing);
 animation: progress-processing-animation 2s var(--n-bezier) infinite;
 `)])])])])])]),Q("@keyframes progress-processing-animation",`
 0% {
 position: absolute;
 left: 0;
 top: 0;
 bottom: 0;
 right: 100%;
 opacity: 1;
 }
 66% {
 position: absolute;
 left: 0;
 top: 0;
 bottom: 0;
 right: 0;
 opacity: 0;
 }
 100% {
 position: absolute;
 left: 0;
 top: 0;
 bottom: 0;
 right: 0;
 opacity: 0;
 }
 `)]),Rr=Object.assign(Object.assign({},Ce.props),{processing:Boolean,type:{type:String,default:"line"},gapDegree:Number,gapOffsetDegree:Number,status:{type:String,default:"default"},railColor:[String,Array],railStyle:[String,Array],color:[String,Array,Object],viewBoxWidth:{type:Number,default:100},strokeWidth:{type:Number,default:7},percentage:[Number,Array],unit:{type:String,default:"%"},showIndicator:{type:Boolean,default:!0},indicatorPosition:{type:String,default:"outside"},indicatorPlacement:{type:String,default:"outside"},indicatorTextColor:String,circleGap:{type:Number,default:1},height:Number,borderRadius:[String,Number],fillBorderRadius:[String,Number],offsetDegree:Number}),Tr=ae({name:"Progress",props:Rr,setup(e){const a=_(()=>e.indicatorPlacement||e.indicatorPosition),p=_(()=>{if(e.gapDegree||e.gapDegree===0)return e.gapDegree;if(e.type==="dashboard")return 75}),{mergedClsPrefixRef:w,inlineThemeDisabled:d}=it(e),u=Ce("Progress","-progress",zr,sr,e,w),f=_(()=>{const{status:R}=e,{common:{cubicBezierEaseInOut:T},self:{fontSize:$,fontSizeCircle:D,railColor:h,railHeight:P,iconSizeCircle:k,iconSizeLine:b,textColorCircle:s,textColorLineInner:I,textColorLineOuter:V,lineBgProcessing:O,fontWeightCircle:j,[He("iconColor",R)]:M,[He("fillColor",R)]:q}}=u.value;return{"--n-bezier":T,"--n-fill-color":q,"--n-font-size":$,"--n-font-size-circle":D,"--n-font-weight-circle":j,"--n-icon-color":M,"--n-icon-size-circle":k,"--n-icon-size-line":b,"--n-line-bg-processing":O,"--n-rail-color":h,"--n-rail-height":P,"--n-text-color-circle":s,"--n-text-color-line-inner":I,"--n-text-color-line-outer":V}}),m=d?Me("progress",_(()=>e.status[0]),f,e):void 0;return{mergedClsPrefix:w,mergedIndicatorPlacement:a,gapDeg:p,cssVars:d?void 0:f,themeClass:m?.themeClass,onRender:m?.onRender}},render(){const{type:e,cssVars:a,indicatorTextColor:p,showIndicator:w,status:d,railColor:u,railStyle:f,color:m,percentage:R,viewBoxWidth:T,strokeWidth:$,mergedIndicatorPlacement:D,unit:h,borderRadius:P,fillBorderRadius:k,height:b,processing:s,circleGap:I,mergedClsPrefix:V,gapDeg:O,gapOffsetDegree:j,themeClass:M,$slots:q,onRender:E}=this;return E?.(),o("div",{class:[M,`${V}-progress`,`${V}-progress--${e}`,`${V}-progress--${d}`],style:a,"aria-valuemax":100,"aria-valuemin":0,"aria-valuenow":R,role:e==="circle"||e==="line"||e==="dashboard"?"progressbar":"none"},e==="circle"||e==="dashboard"?o(xr,{clsPrefix:V,status:d,showIndicator:w,indicatorTextColor:p,railColor:u,fillColor:m,railStyle:f,offsetDegree:this.offsetDegree,percentage:R,viewBoxWidth:T,strokeWidth:$,gapDegree:O===void 0?e==="dashboard"?75:0:O,gapOffsetDegree:j,unit:h},q):e==="line"?o(Sr,{clsPrefix:V,status:d,showIndicator:w,indicatorTextColor:p,railColor:u,fillColor:m,railStyle:f,percentage:R,processing:s,indicatorPlacement:D,unit:h,fillBorderRadius:k,railBorderRadius:P,height:b},q):e==="multiple-circle"?o($r,{clsPrefix:V,strokeWidth:$,railColor:u,fillColor:m,railStyle:f,viewBoxWidth:T,percentage:R,showIndicator:w,circleGap:I},q):null)}}),Br=Q([i("slider",`
 display: block;
 padding: calc((var(--n-handle-size) - var(--n-rail-height)) / 2) 0;
 position: relative;
 z-index: 0;
 width: 100%;
 cursor: pointer;
 user-select: none;
 -webkit-user-select: none;
 `,[N("reverse",[i("slider-handles",[i("slider-handle-wrapper",`
 transform: translate(50%, -50%);
 `)]),i("slider-dots",[i("slider-dot",`
 transform: translateX(50%, -50%);
 `)]),N("vertical",[i("slider-handles",[i("slider-handle-wrapper",`
 transform: translate(-50%, -50%);
 `)]),i("slider-marks",[i("slider-mark",`
 transform: translateY(calc(-50% + var(--n-dot-height) / 2));
 `)]),i("slider-dots",[i("slider-dot",`
 transform: translateX(-50%) translateY(0);
 `)])])]),N("vertical",`
 box-sizing: content-box;
 padding: 0 calc((var(--n-handle-size) - var(--n-rail-height)) / 2);
 width: var(--n-rail-width-vertical);
 height: 100%;
 `,[i("slider-handles",`
 top: calc(var(--n-handle-size) / 2);
 right: 0;
 bottom: calc(var(--n-handle-size) / 2);
 left: 0;
 `,[i("slider-handle-wrapper",`
 top: unset;
 left: 50%;
 transform: translate(-50%, 50%);
 `)]),i("slider-rail",`
 height: 100%;
 `,[be("fill",`
 top: unset;
 right: 0;
 bottom: unset;
 left: 0;
 `)]),N("with-mark",`
 width: var(--n-rail-width-vertical);
 margin: 0 32px 0 8px;
 `),i("slider-marks",`
 top: calc(var(--n-handle-size) / 2);
 right: unset;
 bottom: calc(var(--n-handle-size) / 2);
 left: 22px;
 font-size: var(--n-mark-font-size);
 `,[i("slider-mark",`
 transform: translateY(50%);
 white-space: nowrap;
 `)]),i("slider-dots",`
 top: calc(var(--n-handle-size) / 2);
 right: unset;
 bottom: calc(var(--n-handle-size) / 2);
 left: 50%;
 `,[i("slider-dot",`
 transform: translateX(-50%) translateY(50%);
 `)])]),N("disabled",`
 cursor: not-allowed;
 opacity: var(--n-opacity-disabled);
 `,[i("slider-handle",`
 cursor: not-allowed;
 `)]),N("with-mark",`
 width: 100%;
 margin: 8px 0 32px 0;
 `),Q("&:hover",[i("slider-rail",{backgroundColor:"var(--n-rail-color-hover)"},[be("fill",{backgroundColor:"var(--n-fill-color-hover)"})]),i("slider-handle",{boxShadow:"var(--n-handle-box-shadow-hover)"})]),N("active",[i("slider-rail",{backgroundColor:"var(--n-rail-color-hover)"},[be("fill",{backgroundColor:"var(--n-fill-color-hover)"})]),i("slider-handle",{boxShadow:"var(--n-handle-box-shadow-hover)"})]),i("slider-marks",`
 position: absolute;
 top: 18px;
 left: calc(var(--n-handle-size) / 2);
 right: calc(var(--n-handle-size) / 2);
 `,[i("slider-mark",`
 position: absolute;
 transform: translateX(-50%);
 white-space: nowrap;
 `)]),i("slider-rail",`
 width: 100%;
 position: relative;
 height: var(--n-rail-height);
 background-color: var(--n-rail-color);
 transition: background-color .3s var(--n-bezier);
 border-radius: calc(var(--n-rail-height) / 2);
 `,[be("fill",`
 position: absolute;
 top: 0;
 bottom: 0;
 border-radius: calc(var(--n-rail-height) / 2);
 transition: background-color .3s var(--n-bezier);
 background-color: var(--n-fill-color);
 `)]),i("slider-handles",`
 position: absolute;
 top: 0;
 right: calc(var(--n-handle-size) / 2);
 bottom: 0;
 left: calc(var(--n-handle-size) / 2);
 `,[i("slider-handle-wrapper",`
 outline: none;
 position: absolute;
 top: 50%;
 transform: translate(-50%, -50%);
 cursor: pointer;
 display: flex;
 `,[i("slider-handle",`
 height: var(--n-handle-size);
 width: var(--n-handle-size);
 border-radius: 50%;
 overflow: hidden;
 transition: box-shadow .2s var(--n-bezier), background-color .3s var(--n-bezier);
 background-color: var(--n-handle-color);
 box-shadow: var(--n-handle-box-shadow);
 `,[Q("&:hover",`
 box-shadow: var(--n-handle-box-shadow-hover);
 `)]),Q("&:focus",[i("slider-handle",`
 box-shadow: var(--n-handle-box-shadow-focus);
 `,[Q("&:hover",`
 box-shadow: var(--n-handle-box-shadow-active);
 `)])])])]),i("slider-dots",`
 position: absolute;
 top: 50%;
 left: calc(var(--n-handle-size) / 2);
 right: calc(var(--n-handle-size) / 2);
 `,[N("transition-disabled",[i("slider-dot","transition: none;")]),i("slider-dot",`
 transition:
 border-color .3s var(--n-bezier),
 box-shadow .3s var(--n-bezier),
 background-color .3s var(--n-bezier);
 position: absolute;
 transform: translate(-50%, -50%);
 height: var(--n-dot-height);
 width: var(--n-dot-width);
 border-radius: var(--n-dot-border-radius);
 overflow: hidden;
 box-sizing: border-box;
 border: var(--n-dot-border);
 background-color: var(--n-dot-color);
 `,[N("active","border: var(--n-dot-border-active);")])])]),i("slider-handle-indicator",`
 font-size: var(--n-font-size);
 padding: 6px 10px;
 border-radius: var(--n-indicator-border-radius);
 color: var(--n-indicator-text-color);
 background-color: var(--n-indicator-color);
 box-shadow: var(--n-indicator-box-shadow);
 `,[qe()]),i("slider-handle-indicator",`
 font-size: var(--n-font-size);
 padding: 6px 10px;
 border-radius: var(--n-indicator-border-radius);
 color: var(--n-indicator-text-color);
 background-color: var(--n-indicator-color);
 box-shadow: var(--n-indicator-box-shadow);
 `,[N("top",`
 margin-bottom: 12px;
 `),N("right",`
 margin-left: 12px;
 `),N("bottom",`
 margin-top: 12px;
 `),N("left",`
 margin-right: 12px;
 `),qe()]),Ht(i("slider",[i("slider-dot","background-color: var(--n-dot-color-modal);")])),qt(i("slider",[i("slider-dot","background-color: var(--n-dot-color-popover);")]))]);function Je(e){return window.TouchEvent&&e instanceof window.TouchEvent}function Ze(){const e=new Map,a=p=>w=>{e.set(p,w)};return It(()=>{e.clear()}),[e,a]}const _r=0,Dr=Object.assign(Object.assign({},Ce.props),{to:Ne.propTo,defaultValue:{type:[Number,Array],default:0},marks:Object,disabled:{type:Boolean,default:void 0},formatTooltip:Function,keyboard:{type:Boolean,default:!0},min:{type:Number,default:0},max:{type:Number,default:100},step:{type:[Number,String],default:1},range:Boolean,value:[Number,Array],placement:String,showTooltip:{type:Boolean,default:void 0},tooltip:{type:Boolean,default:!0},vertical:Boolean,reverse:Boolean,"onUpdate:value":[Function,Array],onUpdateValue:[Function,Array],onDragstart:[Function],onDragend:[Function]}),Ir=ae({name:"Slider",props:Dr,slots:Object,setup(e){const{mergedClsPrefixRef:a,namespaceRef:p,inlineThemeDisabled:w}=it(e),d=Ce("Slider","-slider",Br,wr,e,a),u=F(null),[f,m]=Ze(),[R,T]=Ze(),$=F(new Set),D=Lt(e),{mergedDisabledRef:h}=D,P=_(()=>{const{step:t}=e;if(Number(t)<=0||t==="mark")return 0;const r=t.toString();let l=0;return r.includes(".")&&(l=r.length-r.indexOf(".")-1),l}),k=F(e.defaultValue),b=Nt(e,"value"),s=lr(b,k),I=_(()=>{const{value:t}=s;return(e.range?t:[t]).map(We)}),V=_(()=>I.value.length>2),O=_(()=>e.placement===void 0?e.vertical?"right":"top":e.placement),j=_(()=>{const{marks:t}=e;return t?Object.keys(t).map(Number.parseFloat):null}),M=F(-1),q=F(-1),E=F(-1),G=F(!1),J=F(!1),L=_(()=>{const{vertical:t,reverse:r}=e;return t?r?"top":"bottom":r?"right":"left"}),ue=_(()=>{if(V.value)return;const t=I.value,r=fe(e.range?Math.min(...t):e.min),l=fe(e.range?Math.max(...t):t[0]),{value:C}=L;return e.vertical?{[C]:`${r}%`,height:`${l-r}%`}:{[C]:`${r}%`,width:`${l-r}%`}}),ne=_(()=>{const t=[],{marks:r}=e;if(r){const l=I.value.slice();l.sort((H,U)=>H-U);const{value:C}=L,{value:B}=V,{range:W}=e,X=B?()=>!1:H=>W?H>=l[0]&&H<=l[l.length-1]:H<=l[0];for(const H of Object.keys(r)){const U=Number(H);t.push({active:X(U),key:U,label:r[H],style:{[C]:`${fe(U)}%`}})}}return t});function g(t,r){const l=fe(t),{value:C}=L;return{[C]:`${l}%`,zIndex:r===M.value?1:0}}function y(t){return e.showTooltip||E.value===t||M.value===t&&G.value}function c(t){return G.value?!(M.value===t&&q.value===t):!0}function x(t){var r;~t&&(M.value=t,(r=f.get(t))===null||r===void 0||r.focus())}function z(){R.forEach((t,r)=>{y(r)&&t.syncPosition()})}function Fe(t){const{"onUpdate:value":r,onUpdateValue:l}=e,{nTriggerFormInput:C,nTriggerFormChange:B}=D;l&&ye(l,t),r&&ye(r,t),k.value=t,C(),B()}function je(t){const{range:r}=e;if(r){if(Array.isArray(t)){const{value:l}=I;t.join()!==l.join()&&Fe(t)}}else Array.isArray(t)||I.value[0]!==t&&Fe(t)}function $e(t,r){if(e.range){const l=I.value.slice();l.splice(r,1,t),je(l)}else je(t)}function ze(t,r,l){const C=l!==void 0;l||(l=t-r>0?1:-1);const B=j.value||[],{step:W}=e;if(W==="mark"){const U=ge(t,B.concat(r),C?l:void 0);return U?U.value:r}if(W<=0)return r;const{value:X}=P;let H;if(C){const U=Number((r/W).toFixed(X)),Z=Math.floor(U),Re=U>Z?Z:Z-1,Te=U<Z?Z:Z+1;H=ge(r,[Number((Re*W).toFixed(X)),Number((Te*W).toFixed(X)),...B],l)}else{const U=ct(t);H=ge(t,[...B,U])}return H?We(H.value):r}function We(t){return Math.min(e.max,Math.max(e.min,t))}function fe(t){const{max:r,min:l}=e;return(t-l)/(r-l)*100}function ut(t){const{max:r,min:l}=e;return l+(r-l)*t}function ct(t){const{step:r,min:l}=e;if(Number(r)<=0||r==="mark")return t;const C=Math.round((t-l)/r)*r+l;return Number(C.toFixed(P.value))}function ge(t,r=j.value,l){if(!r?.length)return null;let C=null,B=-1;for(;++B<r.length;){const W=r[B]-t,X=Math.abs(W);(l===void 0||W*l>0)&&(C===null||X<C.distance)&&(C={index:B,distance:X,value:r[B]})}return C}function Oe(t){const r=u.value;if(!r)return;const l=Je(t)?t.touches[0]:t,C=r.getBoundingClientRect();let B;return e.vertical?B=(C.bottom-l.clientY)/C.height:B=(l.clientX-C.left)/C.width,e.reverse&&(B=1-B),ut(B)}function ft(t){if(h.value||!e.keyboard)return;const{vertical:r,reverse:l}=e;switch(t.key){case"ArrowUp":t.preventDefault(),pe(r&&l?-1:1);break;case"ArrowRight":t.preventDefault(),pe(!r&&l?-1:1);break;case"ArrowDown":t.preventDefault(),pe(r&&l?1:-1);break;case"ArrowLeft":t.preventDefault(),pe(!r&&l?1:-1);break}}function pe(t){const r=M.value;if(r===-1)return;const{step:l}=e,C=I.value[r],B=Number(l)<=0||l==="mark"?C:C+l*t;$e(ze(B,C,t>0?1:-1),r)}function gt(t){var r,l;if(h.value||!Je(t)&&t.button!==_r)return;const C=Oe(t);if(C===void 0)return;const B=I.value.slice(),W=e.range?(l=(r=ge(C,B))===null||r===void 0?void 0:r.index)!==null&&l!==void 0?l:-1:0;W!==-1&&(t.preventDefault(),x(W),pt(),$e(ze(C,I.value[W]),W))}function pt(){G.value||(G.value=!0,e.onDragstart&&ye(e.onDragstart),we("touchend",document,ve),we("mouseup",document,ve),we("touchmove",document,me),we("mousemove",document,me))}function he(){G.value&&(G.value=!1,e.onDragend&&ye(e.onDragend),ke("touchend",document,ve),ke("mouseup",document,ve),ke("touchmove",document,me),ke("mousemove",document,me))}function me(t){const{value:r}=M;if(!G.value||r===-1){he();return}const l=Oe(t);l!==void 0&&$e(ze(l,I.value[r]),r)}function ve(){he()}function ht(t){M.value=t,h.value||(E.value=t)}function mt(t){M.value===t&&(M.value=-1,he()),E.value===t&&(E.value=-1)}function vt(t){E.value=t}function bt(t){E.value===t&&(E.value=-1)}De(M,(t,r)=>{Be(()=>q.value=r)}),De(s,()=>{if(e.marks){if(J.value)return;J.value=!0,Be(()=>{J.value=!1})}Be(z)}),Mt(()=>{he()});const Ue=_(()=>{const{self:{markFontSize:t,railColor:r,railColorHover:l,fillColor:C,fillColorHover:B,handleColor:W,opacityDisabled:X,dotColor:H,dotColorModal:U,handleBoxShadow:Z,handleBoxShadowHover:Re,handleBoxShadowActive:Te,handleBoxShadowFocus:yt,dotBorder:wt,dotBoxShadow:kt,railHeight:xt,railWidthVertical:Ct,handleSize:St,dotHeight:$t,dotWidth:zt,dotBorderRadius:Rt,fontSize:Tt,dotBorderActive:Bt,dotColorPopover:_t},common:{cubicBezierEaseInOut:Dt}}=d.value;return{"--n-bezier":Dt,"--n-dot-border":wt,"--n-dot-border-active":Bt,"--n-dot-border-radius":Rt,"--n-dot-box-shadow":kt,"--n-dot-color":H,"--n-dot-color-modal":U,"--n-dot-color-popover":_t,"--n-dot-height":$t,"--n-dot-width":zt,"--n-fill-color":C,"--n-fill-color-hover":B,"--n-font-size":Tt,"--n-handle-box-shadow":Z,"--n-handle-box-shadow-active":Te,"--n-handle-box-shadow-focus":yt,"--n-handle-box-shadow-hover":Re,"--n-handle-color":W,"--n-handle-size":St,"--n-opacity-disabled":X,"--n-rail-color":r,"--n-rail-color-hover":l,"--n-rail-height":xt,"--n-rail-width-vertical":Ct,"--n-mark-font-size":t}}),le=w?Me("slider",void 0,Ue,e):void 0,Ae=_(()=>{const{self:{fontSize:t,indicatorColor:r,indicatorBoxShadow:l,indicatorTextColor:C,indicatorBorderRadius:B}}=d.value;return{"--n-font-size":t,"--n-indicator-border-radius":B,"--n-indicator-box-shadow":l,"--n-indicator-color":r,"--n-indicator-text-color":C}}),ie=w?Me("slider-indicator",void 0,Ae,e):void 0;return{mergedClsPrefix:a,namespace:p,uncontrolledValue:k,mergedValue:s,mergedDisabled:h,mergedPlacement:O,isMounted:Xt(),adjustedTo:Ne(e),dotTransitionDisabled:J,markInfos:ne,isShowTooltip:y,shouldKeepTooltipTransition:c,handleRailRef:u,setHandleRefs:m,setFollowerRefs:T,fillStyle:ue,getHandleStyle:g,activeIndex:M,arrifiedValues:I,followerEnabledIndexSet:$,handleRailMouseDown:gt,handleHandleFocus:ht,handleHandleBlur:mt,handleHandleMouseEnter:vt,handleHandleMouseLeave:bt,handleRailKeyDown:ft,indicatorCssVars:w?void 0:Ae,indicatorThemeClass:ie?.themeClass,indicatorOnRender:ie?.onRender,cssVars:w?void 0:Ue,themeClass:le?.themeClass,onRender:le?.onRender}},render(){var e;const{mergedClsPrefix:a,themeClass:p,formatTooltip:w}=this;return(e=this.onRender)===null||e===void 0||e.call(this),o("div",{class:[`${a}-slider`,p,{[`${a}-slider--disabled`]:this.mergedDisabled,[`${a}-slider--active`]:this.activeIndex!==-1,[`${a}-slider--with-mark`]:this.marks,[`${a}-slider--vertical`]:this.vertical,[`${a}-slider--reverse`]:this.reverse}],style:this.cssVars,onKeydown:this.handleRailKeyDown,onMousedown:this.handleRailMouseDown,onTouchstart:this.handleRailMouseDown},o("div",{class:`${a}-slider-rail`},o("div",{class:`${a}-slider-rail__fill`,style:this.fillStyle}),this.marks?o("div",{class:[`${a}-slider-dots`,this.dotTransitionDisabled&&`${a}-slider-dots--transition-disabled`]},this.markInfos.map(d=>o("div",{key:d.key,class:[`${a}-slider-dot`,{[`${a}-slider-dot--active`]:d.active}],style:d.style}))):null,o("div",{ref:"handleRailRef",class:`${a}-slider-handles`},this.arrifiedValues.map((d,u)=>{const f=this.isShowTooltip(u);return o(or,null,{default:()=>[o(ar,null,{default:()=>o("div",{ref:this.setHandleRefs(u),class:`${a}-slider-handle-wrapper`,tabindex:this.mergedDisabled?-1:0,role:"slider","aria-valuenow":d,"aria-valuemin":this.min,"aria-valuemax":this.max,"aria-orientation":this.vertical?"vertical":"horizontal","aria-disabled":this.disabled,style:this.getHandleStyle(d,u),onFocus:()=>{this.handleHandleFocus(u)},onBlur:()=>{this.handleHandleBlur(u)},onMouseenter:()=>{this.handleHandleMouseEnter(u)},onMouseleave:()=>{this.handleHandleMouseLeave(u)}},Gt(this.$slots.thumb,()=>[o("div",{class:`${a}-slider-handle`})]))}),this.tooltip&&o(nr,{ref:this.setFollowerRefs(u),show:f,to:this.adjustedTo,enabled:this.showTooltip&&!this.range||this.followerEnabledIndexSet.has(u),teleportDisabled:this.adjustedTo===Ne.tdkey,placement:this.mergedPlacement,containerClass:this.namespace},{default:()=>o(Pt,{name:"fade-in-scale-up-transition",appear:this.isMounted,css:this.shouldKeepTooltipTransition(u),onEnter:()=>{this.followerEnabledIndexSet.add(u)},onAfterLeave:()=>{this.followerEnabledIndexSet.delete(u)}},{default:()=>{var m;return f?((m=this.indicatorOnRender)===null||m===void 0||m.call(this),o("div",{class:[`${a}-slider-handle-indicator`,this.indicatorThemeClass,`${a}-slider-handle-indicator--${this.mergedPlacement}`],style:this.indicatorCssVars},typeof w=="function"?w(d):d)):null}})})]})})),this.marks?o("div",{class:`${a}-slider-marks`},this.markInfos.map(d=>o("div",{key:d.key,class:`${a}-slider-mark`,style:d.style},typeof d.label=="function"?d.label():d.label))):null))}}),ee={tasks:e=>se.get("/work-tasks",{params:e}).then(a=>a.data),task:e=>se.get(`/work-tasks/${e}`).then(a=>a.data),createTask:(e,a)=>se.post("/work-tasks",e,a).then(p=>p.data),updateTask:(e,a,p)=>se.patch(`/work-tasks/${e}`,a,p).then(w=>w.data),deleteTask:(e,a)=>se.delete(`/work-tasks/${e}`,{headers:{"If-Match":String(a)}}),taskTags:()=>se.get("/work-task-tags").then(e=>e.data)},Pr=[{label:"未完成",value:"未完成"},{label:"已完成",value:"已完成"}];function Mr(){return{keyword:"",tags:[],status:null}}function Se(e){const a=[],p=new Set;for(const w of e.split(/[,，]/)){const d=w.trim();d===""||p.has(d)||(p.add(d),a.push(d))}return a}function dt(e){return Se(e.join(",")).join(",")}function et(e){const a={};return e.keyword.trim()&&(a.keyword=e.keyword.trim()),e.tags.length>0&&(a.tags=dt(e.tags)),e.status&&(a.status=e.status),a}function Nr(e){const a=String(e.status??"");return{keyword:String(e.keyword??""),tags:Se(String(e.tags??"")),status:a==="未完成"||a==="已完成"?a:null}}function Vr(e){return`${Math.min(100,Math.max(0,Math.round(e)))}%`}const Fr={class:"progress-field"},jr={class:"modal-footer"},Wr={class:"modal-footer-left"},Or={class:"modal-footer-right"},Ur=ae({__name:"WorkTaskFormModal",props:{show:{type:Boolean},taskId:{default:null},readonly:{type:Boolean,default:!1}},emits:["update:show","saved"],setup(e,{emit:a}){const p=e,w=a,d=dr(),u=ur(),f=_(()=>p.taskId!==null&&p.taskId!==void 0),m=F(null),R=F(!1),T=F(!1),$=Jt(),D=F(!1),h=F([]),P=F(!1),k=F([]),b=F(1),s=Ft({name:"",steps:"",start:null,end:null,owner:"",progress:0,remark:"",tags:[]}),I={name:{required:!0,message:"请输入工作任务",trigger:["input","blur"]}},{changedCount:V,isDirty:O,markClean:j}=Zt(()=>({name:s.name,steps:s.steps,start:s.start,end:s.end,owner:s.owner,progress:s.progress,remark:s.remark,tags:[...s.tags],image_ids:h.value.map(c=>c.id)})),{requestClose:M}=er({isDirty:()=>!p.readonly&&O.value,close:()=>{L()}});function q(){Object.assign(s,{name:"",steps:"",start:null,end:null,owner:"",progress:0,remark:"",tags:[]}),h.value=[],b.value=1,$.reset(),j(),m.value?.restoreValidation()}function E(c){Object.assign(s,{name:c.name,steps:c.steps??"",start:Ye(c.start_date),end:Ye(c.end_date),owner:c.owner??"",progress:c.progress,remark:c.remark??"",tags:Se(c.tags)}),h.value=[...c.images],b.value=c.version}async function G(){try{k.value=(await ee.taskTags()).map(c=>({label:c,value:c}))}catch{}}async function J(){R.value=!0,q();try{await G(),f.value&&p.taskId!==null&&p.taskId!==void 0&&E(await ee.task(p.taskId)),j()}catch(c){d.error(c instanceof Error?c.message:"加载任务失败")}finally{R.value=!1}}De(()=>p.show,c=>{c&&J()});function L(){w("update:show",!1)}const ue=_(()=>{const c=new Set(k.value.map(z=>String(z.value)));return[...s.tags.filter(z=>!c.has(z)).map(z=>({label:z,value:z})),...k.value]});function ne(){return{name:s.name.trim(),steps:s.steps.trim()||null,start_date:s.start===null?null:Xe(s.start),end_date:s.end===null?null:Xe(s.end),owner:s.owner.trim()||null,progress:s.progress??0,remark:s.remark.trim()||null,tags:dt(s.tags),image_ids:h.value.map(c=>c.id)}}async function g(){try{await m.value?.validate()}catch{return}if(s.start!==null&&s.end!==null&&s.end<s.start){d.error("完成时间不能早于开始时间");return}T.value=!0;try{if(f.value&&p.taskId!==null&&p.taskId!==void 0){const c=await ee.task(p.taskId);await ee.updateTask(p.taskId,{...ne(),version:c.version},Le($.current())),d.success("保存成功")}else await ee.createTask(ne(),Le($.current())),d.success("新增成功");$.reset(),j(),w("saved"),L()}catch(c){d.error(c instanceof Error?c.message:"保存失败")}finally{T.value=!1}}function y(){const c=p.taskId;c!=null&&u.warning({draggable:!0,title:"确认删除任务",content:`确定删除“${s.name}”吗？删除后不可恢复。`,positiveText:"确认删除",negativeText:"取消",onPositiveClick:async()=>{D.value=!0;try{await ee.deleteTask(c,b.value),d.success("任务已删除"),w("saved"),L()}catch(x){return d.error(x instanceof Error?x.message:"删除失败"),!1}finally{D.value=!1}return!0}})}return(c,x)=>(te(),xe(tr,{show:e.show,"storage-key":"work-task",detail:e.readonly,title:e.readonly?"任务详情":f.value?"编辑任务":"新增任务","drawer-width":"min(720px, 100vw)","modal-width":"min(760px, calc(100vw - 24px))","onUpdate:show":L,onClose:n(M),onMaskClick:n(M),onEsc:n(M)},{footer:S(()=>[A("div",jr,[A("div",Wr,[f.value&&!e.readonly?(te(),xe(n(oe),{key:0,type:"error",ghost:"",loading:D.value,onClick:y},{default:S(()=>[...x[12]||(x[12]=[re(" 删除 ",-1)])]),_:1},8,["loading"])):Ie("",!0)]),A("div",Or,[e.readonly?(te(),xe(n(oe),{key:0,onClick:L},{default:S(()=>[...x[13]||(x[13]=[re("关闭",-1)])]),_:1})):(te(),Pe(Vt,{key:1},[v(n(oe),{onClick:L},{default:S(()=>[...x[14]||(x[14]=[re("取消",-1)])]),_:1}),v(n(oe),{type:"primary",loading:T.value,disabled:P.value,onClick:g},{default:S(()=>[re(tt(f.value?`保存修改（${n(V)} 项）`:"保存"),1)]),_:1},8,["loading","disabled"])],64))])])]),default:S(()=>[v(n(fr),{ref_key:"formRef",ref:m,model:s,rules:I,"label-placement":"top",size:"small",disabled:R.value||e.readonly},{default:S(()=>[v(n(cr),{cols:2,"x-gap":20,"y-gap":20},{default:S(()=>[v(n(Y),{span:2},{default:S(()=>[v(n(K),{label:"工作任务",path:"name"},{default:S(()=>[v(n(ce),{value:s.name,"onUpdate:value":x[0]||(x[0]=z=>s.name=z),type:"textarea",autosize:{minRows:1,maxRows:3},maxlength:"500","show-count":"",placeholder:"如：311区域流量计未试运"},null,8,["value"])]),_:1})]),_:1}),v(n(Y),{span:2},{default:S(()=>[v(n(K),{label:"事项或步骤"},{default:S(()=>[v(n(ce),{value:s.steps,"onUpdate:value":x[1]||(x[1]=z=>s.steps=z),type:"textarea",autosize:{minRows:2,maxRows:5},maxlength:"1000",placeholder:"这一步要做什么、有什么注意事项"},null,8,["value"])]),_:1})]),_:1}),v(n(Y),null,{default:S(()=>[v(n(K),{label:"开始时间"},{default:S(()=>[v(n(Ke),{value:s.start,"onUpdate:value":x[2]||(x[2]=z=>s.start=z),type:"date",clearable:"",class:"full-width"},null,8,["value"])]),_:1})]),_:1}),v(n(Y),null,{default:S(()=>[v(n(K),{label:"完成时间"},{default:S(()=>[v(n(Ke),{value:s.end,"onUpdate:value":x[3]||(x[3]=z=>s.end=z),type:"date",clearable:"",class:"full-width"},null,8,["value"])]),_:1})]),_:1}),v(n(Y),null,{default:S(()=>[v(n(K),{label:"责任人"},{default:S(()=>[v(n(ce),{value:s.owner,"onUpdate:value":x[4]||(x[4]=z=>s.owner=z),maxlength:"255",placeholder:"如：王杰，李刚，方向清"},null,8,["value"])]),_:1})]),_:1}),v(n(Y),null,{default:S(()=>[v(n(K),{label:"完成度"},{default:S(()=>[A("div",Fr,[v(n(Ir),{value:s.progress,"onUpdate:value":x[5]||(x[5]=z=>s.progress=z),min:0,max:100,step:1},null,8,["value"]),v(n(gr),{value:s.progress,"onUpdate:value":x[6]||(x[6]=z=>s.progress=z),min:0,max:100,"show-button":!1,class:"progress-number"},null,8,["value"]),x[11]||(x[11]=A("span",{class:"progress-suffix"},"%",-1))])]),_:1})]),_:1}),v(n(Y),{span:2},{default:S(()=>[v(n(K),{label:"备注"},{default:S(()=>[v(n(ce),{value:s.remark,"onUpdate:value":x[7]||(x[7]=z=>s.remark=z),type:"textarea",autosize:{minRows:2,maxRows:5},maxlength:"1000",placeholder:"处理结果、待办事项等"},null,8,["value"])]),_:1})]),_:1}),v(n(Y),{span:2},{default:S(()=>[v(n(K),{label:"标签"},{default:S(()=>[v(n(Ve),{value:s.tags,"onUpdate:value":x[8]||(x[8]=z=>s.tags=z),options:ue.value,multiple:"",filterable:"",tag:"",clearable:"","max-tag-count":8,placeholder:"选择已有标签或直接输入新标签，回车添加"},null,8,["value","options"])]),_:1})]),_:1}),v(n(Y),{span:2},{default:S(()=>[v(n(K),{label:"图片附件"},{default:S(()=>[v(rr,{files:h.value,"onUpdate:files":x[9]||(x[9]=z=>h.value=z),busy:P.value,"onUpdate:busy":x[10]||(x[10]=z=>P.value=z),disabled:e.readonly},null,8,["files","busy","disabled"])]),_:1})]),_:1})]),_:1})]),_:1},8,["model","disabled"])]),_:1},8,["show","detail","title","onClose","onMaskClick","onEsc"]))}}),Ar=st(Ur,[["__scopeId","data-v-f42293d1"]]),Er={class:"page"},Hr={class:"filter-panel"},qr={class:"filter-grid"},Gr={class:"filter-field"},Lr={class:"filter-field"},Xr={class:"filter-field"},Yr={class:"filter-actions"},Kr={key:0,class:"filter-count"},Qr={class:"filter-action-buttons"},Jr={class:"pagination-bar"},Zr=ae({__name:"WorkTasksView",setup(e){const a=Yt(),p=_(()=>a.can("work:write")),w=vr(),d=F(!1),u=F(null),f=F([]),{items:m,total:R,page:T,pageSize:$,loading:D,filters:h,pageSizeOptions:P,query:k,changePage:b,changePageSize:s,resetFilters:I}=mr({fetch:(g,y)=>ee.tasks({page:y.page,page_size:y.page_size,...et(g)}),initialFilters:Mr,rollbackEmptyPage:!0,urlSync:{routeName:"work-tasks",fromQuery:g=>Nr(g.query),toQuery:g=>et(g)}}),V=_(()=>[h.keyword.trim()||null,h.tags.length>0?"tags":null,h.status].filter(g=>g!==null&&g!=="").length),O=[{key:"index",label:"序号",column:{title:"序号",key:"index",width:64,render:(g,y)=>(T.value-1)*$.value+y+1}},{key:"name",label:"工作任务",column:{title:"工作任务",key:"name",minWidth:220,ellipsis:{tooltip:!0}}},{key:"steps",label:"事项或步骤",column:{title:"事项或步骤",key:"steps",minWidth:200,ellipsis:{tooltip:!0},render:g=>g.steps||"—"}},{key:"start_date",label:"开始时间",column:{title:"开始时间",key:"start_date",width:_e.date,render:g=>g.start_date||"—"}},{key:"end_date",label:"完成时间",column:{title:"完成时间",key:"end_date",width:_e.date,render:g=>g.end_date||"—"}},{key:"owner",label:"责任人",column:{title:"责任人",key:"owner",width:_e.person,ellipsis:{tooltip:!0},render:g=>g.owner||"—"}},{key:"progress",label:"完成度",column:{title:"完成度",key:"progress",width:150,render:g=>o("div",{class:"progress-cell"},[o(Tr,{type:"line",percentage:Math.min(100,Math.max(0,g.progress)),height:6,showIndicator:!1,status:g.progress>=100?"success":"default"}),o("span",{class:"progress-text"},Vr(g.progress))])}},{key:"remark",label:"备注",column:{title:"备注",key:"remark",minWidth:180,ellipsis:{tooltip:!0},render:g=>g.remark||"—"}},{key:"tags",label:"标签",column:{title:"标签",key:"tags",width:180,render:g=>{const y=Se(g.tags);return y.length===0?"—":o("div",{class:"action-row"},y.map(c=>o(br,{size:"small",bordered:!1,type:"info"},{default:()=>c})))}}},{key:"images",label:"图片",column:{title:"图片",key:"images",width:140,render:g=>o(Qt,{images:g.images})}}],j=F(O.map(g=>g.key)),M=O.map(g=>({label:g.label,value:g.key})),q=_(()=>pr(O.filter(g=>j.value.includes(g.key)).map(g=>g.column))),E=_(()=>hr(q.value));async function G(){try{f.value=(await ee.taskTags()).map(g=>({label:g,value:g}))}catch{}}function J(){u.value=null,d.value=!0}function L(g){u.value=g.id,d.value=!0}function ue(g){return{style:"cursor: pointer",onMousedown:w.onMouseDown,onClick:y=>{w.shouldIgnore(y)||L(g)}}}async function ne(){await k(),await G()}return jt(G),(g,y)=>(te(),Pe("div",Er,[v(n(Ge),{class:"filter-card",bordered:!1},{default:S(()=>[A("div",Hr,[A("div",qr,[A("label",Gr,[y[7]||(y[7]=A("span",null,"关键词",-1)),v(n(ce),{value:n(h).keyword,"onUpdate:value":y[0]||(y[0]=c=>n(h).keyword=c),placeholder:"工作任务 / 事项或步骤 / 责任人 / 备注 / 标签，可用 | 分隔",clearable:"",onKeyup:Wt(n(k),["enter"])},null,8,["value","onKeyup"])]),A("label",Lr,[y[8]||(y[8]=A("span",null,"标签",-1)),v(n(Ve),{value:n(h).tags,"onUpdate:value":y[1]||(y[1]=c=>n(h).tags=c),options:f.value,multiple:"",filterable:"",clearable:"","max-tag-count":3,placeholder:"可多选，命中任意一个即可"},null,8,["value","options"])]),A("label",Xr,[y[9]||(y[9]=A("span",null,"完成状态",-1)),v(n(Ve),{value:n(h).status,"onUpdate:value":y[2]||(y[2]=c=>n(h).status=c),options:n(Pr),placeholder:"不限",clearable:""},null,8,["value","options"])])]),A("div",Yr,[V.value?(te(),Pe("span",Kr,"已启用 "+tt(V.value)+" 项",1)):Ie("",!0),v(Kt,{value:j.value,options:n(M),"storage-key":"work.work-tasks.visible-columns.v1","onUpdate:value":y[3]||(y[3]=c=>j.value=c)},null,8,["value","options"]),A("div",Qr,[p.value?(te(),xe(n(oe),{key:0,type:"primary",onClick:J},{default:S(()=>[...y[10]||(y[10]=[re("新增任务",-1)])]),_:1})):Ie("",!0),v(n(oe),{onClick:n(I)},{default:S(()=>[...y[11]||(y[11]=[re("重置",-1)])]),_:1},8,["onClick"]),v(n(oe),{type:"primary",onClick:n(k)},{default:S(()=>[...y[12]||(y[12]=[re("查询",-1)])]),_:1},8,["onClick"])])])])]),_:1}),v(n(Ge),{class:"data-card",bordered:!1},{default:S(()=>[v(Ot,{"storage-key":"work/work-tasks",remote:"",bordered:!1,columns:q.value,data:n(m),loading:n(D),"row-props":ue,"row-key":c=>c.id,"scroll-x":E.value},null,8,["columns","data","loading","row-key","scroll-x"]),A("div",Jr,[v(n(Ut),{page:n(T),"onUpdate:page":[y[4]||(y[4]=c=>Ee(T)?T.value=c:null),n(b)],"page-size":n($),"onUpdate:pageSize":[y[5]||(y[5]=c=>Ee($)?$.value=c:null),n(s)],"item-count":n(R),"page-sizes":n(P),"show-size-picker":""},null,8,["page","page-size","item-count","page-sizes","onUpdate:page","onUpdate:pageSize"])])]),_:1}),v(Ar,{show:d.value,"onUpdate:show":y[6]||(y[6]=c=>d.value=c),"task-id":u.value,readonly:!p.value,onSaved:ne},null,8,["show","task-id","readonly"])]))}}),Jo=st(Zr,[["__scopeId","data-v-dd835b90"]]);export{Jo as default};
