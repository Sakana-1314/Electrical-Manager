import{j as oe,k as o,c as P,ae as Bt,q as Dt,r as V,w as Ie,b as It,x as Be,t as Pt,S as xe,U as S,L as i,Q as de,V as v,W as L,h as te,Y as Qe,R as Je,X as Mt,F as _t,G as Nt,d as Vt,a6 as Ft}from"./vendor-vue-Di_EGS4a.js";import{H as Wt,M as Ze,al as et,am as tt,an as rt,ao as ot,ap as jt,l as Q,o as l,q as N,e as at,x as Ce,z as Pe,aa as Ue,t as be,aq as Ae,ag as Ot,ah as Ut,ar as At,as as Et,w as Ht,D as ye,at as we,au as ke,ac as ie,B as re,_ as nt,u as qt}from"./index-DLM3Hznh.js";import{C as Gt}from"./ColumnVisibilityPicker-DZZNhsLS.js";import{D as Lt}from"./DataTable-B8p1zAz8.js";import{_ as Xt}from"./FilterPanel.vue_vue_type_script_setup_true_lang-BjM5DRaE.js";import{I as Kt}from"./ImageThumbnails-CYE53Z3b.js";import{s as Ee,u as Yt}from"./useSubmitKey-DiP6y280.js";import{_ as Qt}from"./FormSurface.vue_vue_type_script_setup_true_lang-C80I7uT0.js";import{I as Jt}from"./ImageUploader-JUkAvP3E.js";import{a as He,d as qe}from"./time-C-h7-CII.js";import{u as Zt,a as er}from"./useFormDiff-BC8Nq1sr.js";import{B as tr,a as rr,b as or,u as Me}from"./Popover-Cxng3KgY.js";import{u as ar}from"./use-merged-state-CCL4jLI7.js";import{s as nr,p as lr}from"./_common-DX-ngJbi.js";import{u as ir}from"./use-message-CQq41y1i.js";import{u as sr}from"./composables-Gl_j9sq9.js";import{N as dr,a as K}from"./Grid-B6pffFUY.js";import{a as Y,_ as ur}from"./FormItem--j-Kq_kK.js";import{_ as ce}from"./Input-BpjbVnAw.js";import{_ as Ge}from"./DatePicker-CO8F6eYY.js";import{N as cr}from"./InputNumber-DTviGId5.js";import{_ as _e}from"./Select-D2De1MJs.js";import{t as De,p as fr}from"./table-CdGB4khp.js";import{u as gr}from"./usePagedTable-ldd0HJOL.js";import{c as pr}from"./tableRowNavigation-D1nTqGi5.js";import{f as se}from"./format-length-B-p6aW7q.js";import{N as hr}from"./Tag-D866j10i.js";import"./Checkbox-CRQKxuHN.js";import"./light-Cg_JgJC_.js";import"./PersistentDataTable.vue_vue_type_script_setup_true_lang-Dru1p0Gm.js";import"./light-CFW6w6y1.js";import"./light-BTEZnngF.js";import"./light-B00NWjB1.js";import"./light-CJ4o8L7S.js";import"./light-BZ7p9vQs.js";import"./light-AP1GbADN.js";import"./light-Bfj46zCV.js";import"./light-CCZ_nXTd.js";import"./Tooltip-DLLGb8PI.js";import"./get-N2-jkZ46.js";import"./Dropdown-BguuXbhf.js";import"./Icon-BLyKMegp.js";import"./light-CBQUB_7H.js";import"./use-keyboard-CYKMOGIW.js";import"./get-slot-Bk_rJcZu.js";import"./Selection-Cek4mXYR.js";import"./cssr-CzuKY51D.js";import"./Empty-BbRb2fT6.js";import"./use-locale-DMAvn4x3.js";import"./Forward-D2HtWBxg.js";import"./download-C2161hUv.js";import"./useTableMode-C1xN6g38.js";import"./FilterExpandButton-CG8EC7hi.js";import"./image-DYEyoxzR.js";import"./files-BQXx0Zy3.js";import"./light-CuKN02Gx.js";import"./light-DfY2pbRI.js";import"./Add-C0DQIDW7.js";import"./routeQuery-Brz7hMRF.js";import"./_common-5fSvgue4.js";function mr(e){const a="rgba(0, 0, 0, .85)",p="0 2px 8px 0 rgba(0, 0, 0, 0.12)",{railColor:w,primaryColor:d,baseColor:u,cardColor:c,modalColor:h,popoverColor:R,borderRadius:I,fontSize:T,opacityDisabled:B}=e;return Object.assign(Object.assign({},nr),{fontSize:T,markFontSize:T,railColor:w,railColorHover:w,fillColor:d,fillColorHover:d,opacityDisabled:B,handleColor:"#FFF",dotColor:c,dotColorModal:h,dotColorPopover:R,handleBoxShadow:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowHover:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowActive:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowFocus:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",indicatorColor:a,indicatorBoxShadow:p,indicatorTextColor:u,indicatorBorderRadius:I,dotBorder:`2px solid ${w}`,dotBorderActive:`2px solid ${d}`,dotBoxShadow:""})}const vr={common:Wt,self:mr},br={success:o(ot,null),error:o(rt,null),warning:o(tt,null),info:o(et,null)},yr=oe({name:"ProgressCircle",props:{clsPrefix:{type:String,required:!0},status:{type:String,required:!0},strokeWidth:{type:Number,required:!0},fillColor:[String,Object],railColor:String,railStyle:[String,Object],percentage:{type:Number,default:0},offsetDegree:{type:Number,default:0},showIndicator:{type:Boolean,required:!0},indicatorTextColor:String,unit:String,viewBoxWidth:{type:Number,required:!0},gapDegree:{type:Number,required:!0},gapOffsetDegree:{type:Number,default:0}},setup(e,{slots:a}){const p=P(()=>{const u="gradient",{fillColor:c}=e;return typeof c=="object"?`${u}-${jt(JSON.stringify(c))}`:u});function w(u,c,h,R){const{gapDegree:I,viewBoxWidth:T,strokeWidth:B}=e,b=50,$=0,C=b,m=0,s=2*b,M=50+B/2,F=`M ${M},${M} m ${$},${C}
      a ${b},${b} 0 1 1 ${m},${-s}
      a ${b},${b} 0 1 1 ${-m},${s}`,E=Math.PI*2*b,W={stroke:R==="rail"?h:typeof e.fillColor=="object"?`url(#${p.value})`:h,strokeDasharray:`${Math.min(u,100)/100*(E-I)}px ${T*8}px`,strokeDashoffset:`-${I/2}px`,transformOrigin:c?"center":void 0,transform:c?`rotate(${c}deg)`:void 0};return{pathString:F,pathStyle:W}}const d=()=>{const u=typeof e.fillColor=="object",c=u?e.fillColor.stops[0]:"",h=u?e.fillColor.stops[1]:"";return u&&o("defs",null,o("linearGradient",{id:p.value,x1:"0%",y1:"100%",x2:"100%",y2:"0%"},o("stop",{offset:"0%","stop-color":c}),o("stop",{offset:"100%","stop-color":h})))};return()=>{const{fillColor:u,railColor:c,strokeWidth:h,offsetDegree:R,status:I,percentage:T,showIndicator:B,indicatorTextColor:b,unit:$,gapOffsetDegree:C,clsPrefix:m}=e,{pathString:s,pathStyle:M}=w(100,0,c,"rail"),{pathString:F,pathStyle:E}=w(T,R,u,"fill"),W=100+h;return o("div",{class:`${m}-progress-content`,role:"none"},o("div",{class:`${m}-progress-graph`,"aria-hidden":!0},o("div",{class:`${m}-progress-graph-circle`,style:{transform:C?`rotate(${C}deg)`:void 0}},o("svg",{viewBox:`0 0 ${W} ${W}`},d(),o("g",null,o("path",{class:`${m}-progress-graph-circle-rail`,d:s,"stroke-width":h,"stroke-linecap":"round",fill:"none",style:M})),o("g",null,o("path",{class:[`${m}-progress-graph-circle-fill`,T===0&&`${m}-progress-graph-circle-fill--empty`],d:F,"stroke-width":h,"stroke-linecap":"round",fill:"none",style:E}))))),B?o("div",null,a.default?o("div",{class:`${m}-progress-custom-content`,role:"none"},a.default()):I!=="default"?o("div",{class:`${m}-progress-icon`,"aria-hidden":!0},o(Ze,{clsPrefix:m},{default:()=>br[I]})):o("div",{class:`${m}-progress-text`,style:{color:b},role:"none"},o("span",{class:`${m}-progress-text__percentage`},T),o("span",{class:`${m}-progress-text__unit`},$))):null)}}}),wr={success:o(ot,null),error:o(rt,null),warning:o(tt,null),info:o(et,null)},kr=oe({name:"ProgressLine",props:{clsPrefix:{type:String,required:!0},percentage:{type:Number,default:0},railColor:String,railStyle:[String,Object],fillColor:[String,Object],status:{type:String,required:!0},indicatorPlacement:{type:String,required:!0},indicatorTextColor:String,unit:{type:String,default:"%"},processing:{type:Boolean,required:!0},showIndicator:{type:Boolean,required:!0},height:[String,Number],railBorderRadius:[String,Number],fillBorderRadius:[String,Number]},setup(e,{slots:a}){const p=P(()=>se(e.height)),w=P(()=>{var c,h;return typeof e.fillColor=="object"?`linear-gradient(to right, ${(c=e.fillColor)===null||c===void 0?void 0:c.stops[0]} , ${(h=e.fillColor)===null||h===void 0?void 0:h.stops[1]})`:e.fillColor}),d=P(()=>e.railBorderRadius!==void 0?se(e.railBorderRadius):e.height!==void 0?se(e.height,{c:.5}):""),u=P(()=>e.fillBorderRadius!==void 0?se(e.fillBorderRadius):e.railBorderRadius!==void 0?se(e.railBorderRadius):e.height!==void 0?se(e.height,{c:.5}):"");return()=>{const{indicatorPlacement:c,railColor:h,railStyle:R,percentage:I,unit:T,indicatorTextColor:B,status:b,showIndicator:$,processing:C,clsPrefix:m}=e;return o("div",{class:`${m}-progress-content`,role:"none"},o("div",{class:`${m}-progress-graph`,"aria-hidden":!0},o("div",{class:[`${m}-progress-graph-line`,{[`${m}-progress-graph-line--indicator-${c}`]:!0}]},o("div",{class:`${m}-progress-graph-line-rail`,style:[{backgroundColor:h,height:p.value,borderRadius:d.value},R]},o("div",{class:[`${m}-progress-graph-line-fill`,C&&`${m}-progress-graph-line-fill--processing`],style:{maxWidth:`${e.percentage}%`,background:w.value,height:p.value,lineHeight:p.value,borderRadius:u.value}},c==="inside"?o("div",{class:`${m}-progress-graph-line-indicator`,style:{color:B}},a.default?a.default():`${I}${T}`):null)))),$&&c==="outside"?o("div",null,a.default?o("div",{class:`${m}-progress-custom-content`,style:{color:B},role:"none"},a.default()):b==="default"?o("div",{role:"none",class:`${m}-progress-icon ${m}-progress-icon--as-text`,style:{color:B}},I,T):o("div",{class:`${m}-progress-icon`,"aria-hidden":!0},o(Ze,{clsPrefix:m},{default:()=>wr[b]}))):null)}}});function Le(e,a,p=100){return`m ${p/2} ${p/2-e} a ${e} ${e} 0 1 1 0 ${2*e} a ${e} ${e} 0 1 1 0 -${2*e}`}const xr=oe({name:"ProgressMultipleCircle",props:{clsPrefix:{type:String,required:!0},viewBoxWidth:{type:Number,required:!0},percentage:{type:Array,default:[0]},strokeWidth:{type:Number,required:!0},circleGap:{type:Number,required:!0},showIndicator:{type:Boolean,required:!0},fillColor:{type:Array,default:()=>[]},railColor:{type:Array,default:()=>[]},railStyle:{type:Array,default:()=>[]}},setup(e,{slots:a}){const p=P(()=>e.percentage.map((u,c)=>`${Math.PI*u/100*(e.viewBoxWidth/2-e.strokeWidth/2*(1+2*c)-e.circleGap*c)*2}, ${e.viewBoxWidth*8}`)),w=(d,u)=>{const c=e.fillColor[u],h=typeof c=="object"?c.stops[0]:"",R=typeof c=="object"?c.stops[1]:"";return typeof e.fillColor[u]=="object"&&o("linearGradient",{id:`gradient-${u}`,x1:"100%",y1:"0%",x2:"0%",y2:"100%"},o("stop",{offset:"0%","stop-color":h}),o("stop",{offset:"100%","stop-color":R}))};return()=>{const{viewBoxWidth:d,strokeWidth:u,circleGap:c,showIndicator:h,fillColor:R,railColor:I,railStyle:T,percentage:B,clsPrefix:b}=e;return o("div",{class:`${b}-progress-content`,role:"none"},o("div",{class:`${b}-progress-graph`,"aria-hidden":!0},o("div",{class:`${b}-progress-graph-circle`},o("svg",{viewBox:`0 0 ${d} ${d}`},o("defs",null,B.map(($,C)=>w($,C))),B.map(($,C)=>o("g",{key:C},o("path",{class:`${b}-progress-graph-circle-rail`,d:Le(d/2-u/2*(1+2*C)-c*C,u,d),"stroke-width":u,"stroke-linecap":"round",fill:"none",style:[{strokeDashoffset:0,stroke:I[C]},T[C]]}),o("path",{class:[`${b}-progress-graph-circle-fill`,$===0&&`${b}-progress-graph-circle-fill--empty`],d:Le(d/2-u/2*(1+2*C)-c*C,u,d),"stroke-width":u,"stroke-linecap":"round",fill:"none",style:{strokeDasharray:p.value[C],strokeDashoffset:0,stroke:typeof R[C]=="object"?`url(#gradient-${C})`:R[C]}})))))),h&&a.default?o("div",null,o("div",{class:`${b}-progress-text`},a.default())):null)}}}),Cr=Q([l("progress",{display:"inline-block"},[l("progress-icon",`
 color: var(--n-icon-color);
 transition: color .3s var(--n-bezier);
 `),N("line",`
 width: 100%;
 display: block;
 `,[l("progress-content",`
 display: flex;
 align-items: center;
 `,[l("progress-graph",{flex:1})]),l("progress-custom-content",{marginLeft:"14px"}),l("progress-icon",`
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
 `)])]),N("circle, dashboard",{width:"120px"},[l("progress-custom-content",`
 position: absolute;
 left: 50%;
 top: 50%;
 transform: translateX(-50%) translateY(-50%);
 display: flex;
 align-items: center;
 justify-content: center;
 `),l("progress-text",`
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
 `),l("progress-icon",`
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
 `,[l("progress-text",`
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
 `)]),l("progress-content",{position:"relative"}),l("progress-graph",{position:"relative"},[l("progress-graph-circle",[Q("svg",{verticalAlign:"bottom"}),l("progress-graph-circle-fill",`
 stroke: var(--n-fill-color);
 transition:
 opacity .3s var(--n-bezier),
 stroke .3s var(--n-bezier),
 stroke-dasharray .3s var(--n-bezier);
 `,[N("empty",{opacity:0})]),l("progress-graph-circle-rail",`
 transition: stroke .3s var(--n-bezier);
 overflow: hidden;
 stroke: var(--n-rail-color);
 `)]),l("progress-graph-line",[N("indicator-inside",[l("progress-graph-line-rail",`
 height: 16px;
 line-height: 16px;
 border-radius: 10px;
 `,[l("progress-graph-line-fill",`
 height: inherit;
 border-radius: 10px;
 `),l("progress-graph-line-indicator",`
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
 `,[l("progress-graph-line-rail",`
 flex: 1;
 transition: background-color .3s var(--n-bezier);
 `),l("progress-graph-line-indicator",`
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
 `)]),l("progress-graph-line-rail",`
 position: relative;
 overflow: hidden;
 height: var(--n-rail-height);
 border-radius: 5px;
 background-color: var(--n-rail-color);
 transition: background-color .3s var(--n-bezier);
 `,[l("progress-graph-line-fill",`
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
 `)]),Sr=Object.assign(Object.assign({},Ce.props),{processing:Boolean,type:{type:String,default:"line"},gapDegree:Number,gapOffsetDegree:Number,status:{type:String,default:"default"},railColor:[String,Array],railStyle:[String,Array],color:[String,Array,Object],viewBoxWidth:{type:Number,default:100},strokeWidth:{type:Number,default:7},percentage:[Number,Array],unit:{type:String,default:"%"},showIndicator:{type:Boolean,default:!0},indicatorPosition:{type:String,default:"outside"},indicatorPlacement:{type:String,default:"outside"},indicatorTextColor:String,circleGap:{type:Number,default:1},height:Number,borderRadius:[String,Number],fillBorderRadius:[String,Number],offsetDegree:Number}),$r=oe({name:"Progress",props:Sr,setup(e){const a=P(()=>e.indicatorPlacement||e.indicatorPosition),p=P(()=>{if(e.gapDegree||e.gapDegree===0)return e.gapDegree;if(e.type==="dashboard")return 75}),{mergedClsPrefixRef:w,inlineThemeDisabled:d}=at(e),u=Ce("Progress","-progress",Cr,lr,e,w),c=P(()=>{const{status:R}=e,{common:{cubicBezierEaseInOut:I},self:{fontSize:T,fontSizeCircle:B,railColor:b,railHeight:$,iconSizeCircle:C,iconSizeLine:m,textColorCircle:s,textColorLineInner:M,textColorLineOuter:F,lineBgProcessing:E,fontWeightCircle:W,[Ue("iconColor",R)]:_,[Ue("fillColor",R)]:H}}=u.value;return{"--n-bezier":I,"--n-fill-color":H,"--n-font-size":T,"--n-font-size-circle":B,"--n-font-weight-circle":W,"--n-icon-color":_,"--n-icon-size-circle":C,"--n-icon-size-line":m,"--n-line-bg-processing":E,"--n-rail-color":b,"--n-rail-height":$,"--n-text-color-circle":s,"--n-text-color-line-inner":M,"--n-text-color-line-outer":F}}),h=d?Pe("progress",P(()=>e.status[0]),c,e):void 0;return{mergedClsPrefix:w,mergedIndicatorPlacement:a,gapDeg:p,cssVars:d?void 0:c,themeClass:h?.themeClass,onRender:h?.onRender}},render(){const{type:e,cssVars:a,indicatorTextColor:p,showIndicator:w,status:d,railColor:u,railStyle:c,color:h,percentage:R,viewBoxWidth:I,strokeWidth:T,mergedIndicatorPlacement:B,unit:b,borderRadius:$,fillBorderRadius:C,height:m,processing:s,circleGap:M,mergedClsPrefix:F,gapDeg:E,gapOffsetDegree:W,themeClass:_,$slots:H,onRender:U}=this;return U?.(),o("div",{class:[_,`${F}-progress`,`${F}-progress--${e}`,`${F}-progress--${d}`],style:a,"aria-valuemax":100,"aria-valuemin":0,"aria-valuenow":R,role:e==="circle"||e==="line"||e==="dashboard"?"progressbar":"none"},e==="circle"||e==="dashboard"?o(yr,{clsPrefix:F,status:d,showIndicator:w,indicatorTextColor:p,railColor:u,fillColor:h,railStyle:c,offsetDegree:this.offsetDegree,percentage:R,viewBoxWidth:I,strokeWidth:T,gapDegree:E===void 0?e==="dashboard"?75:0:E,gapOffsetDegree:W,unit:b},H):e==="line"?o(kr,{clsPrefix:F,status:d,showIndicator:w,indicatorTextColor:p,railColor:u,fillColor:h,railStyle:c,percentage:R,processing:s,indicatorPlacement:B,unit:b,fillBorderRadius:C,railBorderRadius:$,height:m},H):e==="multiple-circle"?o(xr,{clsPrefix:F,strokeWidth:T,railColor:u,fillColor:h,railStyle:c,viewBoxWidth:I,percentage:R,showIndicator:w,circleGap:M},H):null)}}),zr=Q([l("slider",`
 display: block;
 padding: calc((var(--n-handle-size) - var(--n-rail-height)) / 2) 0;
 position: relative;
 z-index: 0;
 width: 100%;
 cursor: pointer;
 user-select: none;
 -webkit-user-select: none;
 `,[N("reverse",[l("slider-handles",[l("slider-handle-wrapper",`
 transform: translate(50%, -50%);
 `)]),l("slider-dots",[l("slider-dot",`
 transform: translateX(50%, -50%);
 `)]),N("vertical",[l("slider-handles",[l("slider-handle-wrapper",`
 transform: translate(-50%, -50%);
 `)]),l("slider-marks",[l("slider-mark",`
 transform: translateY(calc(-50% + var(--n-dot-height) / 2));
 `)]),l("slider-dots",[l("slider-dot",`
 transform: translateX(-50%) translateY(0);
 `)])])]),N("vertical",`
 box-sizing: content-box;
 padding: 0 calc((var(--n-handle-size) - var(--n-rail-height)) / 2);
 width: var(--n-rail-width-vertical);
 height: 100%;
 `,[l("slider-handles",`
 top: calc(var(--n-handle-size) / 2);
 right: 0;
 bottom: calc(var(--n-handle-size) / 2);
 left: 0;
 `,[l("slider-handle-wrapper",`
 top: unset;
 left: 50%;
 transform: translate(-50%, 50%);
 `)]),l("slider-rail",`
 height: 100%;
 `,[be("fill",`
 top: unset;
 right: 0;
 bottom: unset;
 left: 0;
 `)]),N("with-mark",`
 width: var(--n-rail-width-vertical);
 margin: 0 32px 0 8px;
 `),l("slider-marks",`
 top: calc(var(--n-handle-size) / 2);
 right: unset;
 bottom: calc(var(--n-handle-size) / 2);
 left: 22px;
 font-size: var(--n-mark-font-size);
 `,[l("slider-mark",`
 transform: translateY(50%);
 white-space: nowrap;
 `)]),l("slider-dots",`
 top: calc(var(--n-handle-size) / 2);
 right: unset;
 bottom: calc(var(--n-handle-size) / 2);
 left: 50%;
 `,[l("slider-dot",`
 transform: translateX(-50%) translateY(50%);
 `)])]),N("disabled",`
 cursor: not-allowed;
 opacity: var(--n-opacity-disabled);
 `,[l("slider-handle",`
 cursor: not-allowed;
 `)]),N("with-mark",`
 width: 100%;
 margin: 8px 0 32px 0;
 `),Q("&:hover",[l("slider-rail",{backgroundColor:"var(--n-rail-color-hover)"},[be("fill",{backgroundColor:"var(--n-fill-color-hover)"})]),l("slider-handle",{boxShadow:"var(--n-handle-box-shadow-hover)"})]),N("active",[l("slider-rail",{backgroundColor:"var(--n-rail-color-hover)"},[be("fill",{backgroundColor:"var(--n-fill-color-hover)"})]),l("slider-handle",{boxShadow:"var(--n-handle-box-shadow-hover)"})]),l("slider-marks",`
 position: absolute;
 top: 18px;
 left: calc(var(--n-handle-size) / 2);
 right: calc(var(--n-handle-size) / 2);
 `,[l("slider-mark",`
 position: absolute;
 transform: translateX(-50%);
 white-space: nowrap;
 `)]),l("slider-rail",`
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
 `)]),l("slider-handles",`
 position: absolute;
 top: 0;
 right: calc(var(--n-handle-size) / 2);
 bottom: 0;
 left: calc(var(--n-handle-size) / 2);
 `,[l("slider-handle-wrapper",`
 outline: none;
 position: absolute;
 top: 50%;
 transform: translate(-50%, -50%);
 cursor: pointer;
 display: flex;
 `,[l("slider-handle",`
 height: var(--n-handle-size);
 width: var(--n-handle-size);
 border-radius: 50%;
 overflow: hidden;
 transition: box-shadow .2s var(--n-bezier), background-color .3s var(--n-bezier);
 background-color: var(--n-handle-color);
 box-shadow: var(--n-handle-box-shadow);
 `,[Q("&:hover",`
 box-shadow: var(--n-handle-box-shadow-hover);
 `)]),Q("&:focus",[l("slider-handle",`
 box-shadow: var(--n-handle-box-shadow-focus);
 `,[Q("&:hover",`
 box-shadow: var(--n-handle-box-shadow-active);
 `)])])])]),l("slider-dots",`
 position: absolute;
 top: 50%;
 left: calc(var(--n-handle-size) / 2);
 right: calc(var(--n-handle-size) / 2);
 `,[N("transition-disabled",[l("slider-dot","transition: none;")]),l("slider-dot",`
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
 `,[N("active","border: var(--n-dot-border-active);")])])]),l("slider-handle-indicator",`
 font-size: var(--n-font-size);
 padding: 6px 10px;
 border-radius: var(--n-indicator-border-radius);
 color: var(--n-indicator-text-color);
 background-color: var(--n-indicator-color);
 box-shadow: var(--n-indicator-box-shadow);
 `,[Ae()]),l("slider-handle-indicator",`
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
 `),Ae()]),Ot(l("slider",[l("slider-dot","background-color: var(--n-dot-color-modal);")])),Ut(l("slider",[l("slider-dot","background-color: var(--n-dot-color-popover);")]))]);function Xe(e){return window.TouchEvent&&e instanceof window.TouchEvent}function Ke(){const e=new Map,a=p=>w=>{e.set(p,w)};return Bt(()=>{e.clear()}),[e,a]}const Rr=0,Tr=Object.assign(Object.assign({},Ce.props),{to:Me.propTo,defaultValue:{type:[Number,Array],default:0},marks:Object,disabled:{type:Boolean,default:void 0},formatTooltip:Function,keyboard:{type:Boolean,default:!0},min:{type:Number,default:0},max:{type:Number,default:100},step:{type:[Number,String],default:1},range:Boolean,value:[Number,Array],placement:String,showTooltip:{type:Boolean,default:void 0},tooltip:{type:Boolean,default:!0},vertical:Boolean,reverse:Boolean,"onUpdate:value":[Function,Array],onUpdateValue:[Function,Array],onDragstart:[Function],onDragend:[Function]}),Br=oe({name:"Slider",props:Tr,slots:Object,setup(e){const{mergedClsPrefixRef:a,namespaceRef:p,inlineThemeDisabled:w}=at(e),d=Ce("Slider","-slider",zr,vr,e,a),u=V(null),[c,h]=Ke(),[R,I]=Ke(),T=V(new Set),B=Et(e),{mergedDisabledRef:b}=B,$=P(()=>{const{step:t}=e;if(Number(t)<=0||t==="mark")return 0;const r=t.toString();let n=0;return r.includes(".")&&(n=r.length-r.indexOf(".")-1),n}),C=V(e.defaultValue),m=Pt(e,"value"),s=ar(m,C),M=P(()=>{const{value:t}=s;return(e.range?t:[t]).map(Fe)}),F=P(()=>M.value.length>2),E=P(()=>e.placement===void 0?e.vertical?"right":"top":e.placement),W=P(()=>{const{marks:t}=e;return t?Object.keys(t).map(Number.parseFloat):null}),_=V(-1),H=V(-1),U=V(-1),q=V(!1),J=V(!1),G=P(()=>{const{vertical:t,reverse:r}=e;return t?r?"top":"bottom":r?"right":"left"}),ue=P(()=>{if(F.value)return;const t=M.value,r=fe(e.range?Math.min(...t):e.min),n=fe(e.range?Math.max(...t):t[0]),{value:x}=G;return e.vertical?{[x]:`${r}%`,height:`${n-r}%`}:{[x]:`${r}%`,width:`${n-r}%`}}),ae=P(()=>{const t=[],{marks:r}=e;if(r){const n=M.value.slice();n.sort((A,O)=>A-O);const{value:x}=G,{value:D}=F,{range:j}=e,X=D?()=>!1:A=>j?A>=n[0]&&A<=n[n.length-1]:A<=n[0];for(const A of Object.keys(r)){const O=Number(A);t.push({active:X(O),key:O,label:r[A],style:{[x]:`${fe(O)}%`}})}}return t});function g(t,r){const n=fe(t),{value:x}=G;return{[x]:`${n}%`,zIndex:r===_.value?1:0}}function y(t){return e.showTooltip||U.value===t||_.value===t&&q.value}function f(t){return q.value?!(_.value===t&&H.value===t):!0}function k(t){var r;~t&&(_.value=t,(r=c.get(t))===null||r===void 0||r.focus())}function z(){R.forEach((t,r)=>{y(r)&&t.syncPosition()})}function Ne(t){const{"onUpdate:value":r,onUpdateValue:n}=e,{nTriggerFormInput:x,nTriggerFormChange:D}=B;n&&ye(n,t),r&&ye(r,t),C.value=t,x(),D()}function Ve(t){const{range:r}=e;if(r){if(Array.isArray(t)){const{value:n}=M;t.join()!==n.join()&&Ne(t)}}else Array.isArray(t)||M.value[0]!==t&&Ne(t)}function $e(t,r){if(e.range){const n=M.value.slice();n.splice(r,1,t),Ve(n)}else Ve(t)}function ze(t,r,n){const x=n!==void 0;n||(n=t-r>0?1:-1);const D=W.value||[],{step:j}=e;if(j==="mark"){const O=ge(t,D.concat(r),x?n:void 0);return O?O.value:r}if(j<=0)return r;const{value:X}=$;let A;if(x){const O=Number((r/j).toFixed(X)),Z=Math.floor(O),Re=O>Z?Z:Z-1,Te=O<Z?Z:Z+1;A=ge(r,[Number((Re*j).toFixed(X)),Number((Te*j).toFixed(X)),...D],n)}else{const O=st(t);A=ge(t,[...D,O])}return A?Fe(A.value):r}function Fe(t){return Math.min(e.max,Math.max(e.min,t))}function fe(t){const{max:r,min:n}=e;return(t-n)/(r-n)*100}function it(t){const{max:r,min:n}=e;return n+(r-n)*t}function st(t){const{step:r,min:n}=e;if(Number(r)<=0||r==="mark")return t;const x=Math.round((t-n)/r)*r+n;return Number(x.toFixed($.value))}function ge(t,r=W.value,n){if(!r?.length)return null;let x=null,D=-1;for(;++D<r.length;){const j=r[D]-t,X=Math.abs(j);(n===void 0||j*n>0)&&(x===null||X<x.distance)&&(x={index:D,distance:X,value:r[D]})}return x}function We(t){const r=u.value;if(!r)return;const n=Xe(t)?t.touches[0]:t,x=r.getBoundingClientRect();let D;return e.vertical?D=(x.bottom-n.clientY)/x.height:D=(n.clientX-x.left)/x.width,e.reverse&&(D=1-D),it(D)}function dt(t){if(b.value||!e.keyboard)return;const{vertical:r,reverse:n}=e;switch(t.key){case"ArrowUp":t.preventDefault(),pe(r&&n?-1:1);break;case"ArrowRight":t.preventDefault(),pe(!r&&n?-1:1);break;case"ArrowDown":t.preventDefault(),pe(r&&n?1:-1);break;case"ArrowLeft":t.preventDefault(),pe(!r&&n?1:-1);break}}function pe(t){const r=_.value;if(r===-1)return;const{step:n}=e,x=M.value[r],D=Number(n)<=0||n==="mark"?x:x+n*t;$e(ze(D,x,t>0?1:-1),r)}function ut(t){var r,n;if(b.value||!Xe(t)&&t.button!==Rr)return;const x=We(t);if(x===void 0)return;const D=M.value.slice(),j=e.range?(n=(r=ge(x,D))===null||r===void 0?void 0:r.index)!==null&&n!==void 0?n:-1:0;j!==-1&&(t.preventDefault(),k(j),ct(),$e(ze(x,M.value[j]),j))}function ct(){q.value||(q.value=!0,e.onDragstart&&ye(e.onDragstart),we("touchend",document,ve),we("mouseup",document,ve),we("touchmove",document,me),we("mousemove",document,me))}function he(){q.value&&(q.value=!1,e.onDragend&&ye(e.onDragend),ke("touchend",document,ve),ke("mouseup",document,ve),ke("touchmove",document,me),ke("mousemove",document,me))}function me(t){const{value:r}=_;if(!q.value||r===-1){he();return}const n=We(t);n!==void 0&&$e(ze(n,M.value[r]),r)}function ve(){he()}function ft(t){_.value=t,b.value||(U.value=t)}function gt(t){_.value===t&&(_.value=-1,he()),U.value===t&&(U.value=-1)}function pt(t){U.value=t}function ht(t){U.value===t&&(U.value=-1)}Ie(_,(t,r)=>{Be(()=>H.value=r)}),Ie(s,()=>{if(e.marks){if(J.value)return;J.value=!0,Be(()=>{J.value=!1})}Be(z)}),It(()=>{he()});const je=P(()=>{const{self:{markFontSize:t,railColor:r,railColorHover:n,fillColor:x,fillColorHover:D,handleColor:j,opacityDisabled:X,dotColor:A,dotColorModal:O,handleBoxShadow:Z,handleBoxShadowHover:Re,handleBoxShadowActive:Te,handleBoxShadowFocus:mt,dotBorder:vt,dotBoxShadow:bt,railHeight:yt,railWidthVertical:wt,handleSize:kt,dotHeight:xt,dotWidth:Ct,dotBorderRadius:St,fontSize:$t,dotBorderActive:zt,dotColorPopover:Rt},common:{cubicBezierEaseInOut:Tt}}=d.value;return{"--n-bezier":Tt,"--n-dot-border":vt,"--n-dot-border-active":zt,"--n-dot-border-radius":St,"--n-dot-box-shadow":bt,"--n-dot-color":A,"--n-dot-color-modal":O,"--n-dot-color-popover":Rt,"--n-dot-height":xt,"--n-dot-width":Ct,"--n-fill-color":x,"--n-fill-color-hover":D,"--n-font-size":$t,"--n-handle-box-shadow":Z,"--n-handle-box-shadow-active":Te,"--n-handle-box-shadow-focus":mt,"--n-handle-box-shadow-hover":Re,"--n-handle-color":j,"--n-handle-size":kt,"--n-opacity-disabled":X,"--n-rail-color":r,"--n-rail-color-hover":n,"--n-rail-height":yt,"--n-rail-width-vertical":wt,"--n-mark-font-size":t}}),ne=w?Pe("slider",void 0,je,e):void 0,Oe=P(()=>{const{self:{fontSize:t,indicatorColor:r,indicatorBoxShadow:n,indicatorTextColor:x,indicatorBorderRadius:D}}=d.value;return{"--n-font-size":t,"--n-indicator-border-radius":D,"--n-indicator-box-shadow":n,"--n-indicator-color":r,"--n-indicator-text-color":x}}),le=w?Pe("slider-indicator",void 0,Oe,e):void 0;return{mergedClsPrefix:a,namespace:p,uncontrolledValue:C,mergedValue:s,mergedDisabled:b,mergedPlacement:E,isMounted:Ht(),adjustedTo:Me(e),dotTransitionDisabled:J,markInfos:ae,isShowTooltip:y,shouldKeepTooltipTransition:f,handleRailRef:u,setHandleRefs:h,setFollowerRefs:I,fillStyle:ue,getHandleStyle:g,activeIndex:_,arrifiedValues:M,followerEnabledIndexSet:T,handleRailMouseDown:ut,handleHandleFocus:ft,handleHandleBlur:gt,handleHandleMouseEnter:pt,handleHandleMouseLeave:ht,handleRailKeyDown:dt,indicatorCssVars:w?void 0:Oe,indicatorThemeClass:le?.themeClass,indicatorOnRender:le?.onRender,cssVars:w?void 0:je,themeClass:ne?.themeClass,onRender:ne?.onRender}},render(){var e;const{mergedClsPrefix:a,themeClass:p,formatTooltip:w}=this;return(e=this.onRender)===null||e===void 0||e.call(this),o("div",{class:[`${a}-slider`,p,{[`${a}-slider--disabled`]:this.mergedDisabled,[`${a}-slider--active`]:this.activeIndex!==-1,[`${a}-slider--with-mark`]:this.marks,[`${a}-slider--vertical`]:this.vertical,[`${a}-slider--reverse`]:this.reverse}],style:this.cssVars,onKeydown:this.handleRailKeyDown,onMousedown:this.handleRailMouseDown,onTouchstart:this.handleRailMouseDown},o("div",{class:`${a}-slider-rail`},o("div",{class:`${a}-slider-rail__fill`,style:this.fillStyle}),this.marks?o("div",{class:[`${a}-slider-dots`,this.dotTransitionDisabled&&`${a}-slider-dots--transition-disabled`]},this.markInfos.map(d=>o("div",{key:d.key,class:[`${a}-slider-dot`,{[`${a}-slider-dot--active`]:d.active}],style:d.style}))):null,o("div",{ref:"handleRailRef",class:`${a}-slider-handles`},this.arrifiedValues.map((d,u)=>{const c=this.isShowTooltip(u);return o(tr,null,{default:()=>[o(rr,null,{default:()=>o("div",{ref:this.setHandleRefs(u),class:`${a}-slider-handle-wrapper`,tabindex:this.mergedDisabled?-1:0,role:"slider","aria-valuenow":d,"aria-valuemin":this.min,"aria-valuemax":this.max,"aria-orientation":this.vertical?"vertical":"horizontal","aria-disabled":this.disabled,style:this.getHandleStyle(d,u),onFocus:()=>{this.handleHandleFocus(u)},onBlur:()=>{this.handleHandleBlur(u)},onMouseenter:()=>{this.handleHandleMouseEnter(u)},onMouseleave:()=>{this.handleHandleMouseLeave(u)}},At(this.$slots.thumb,()=>[o("div",{class:`${a}-slider-handle`})]))}),this.tooltip&&o(or,{ref:this.setFollowerRefs(u),show:c,to:this.adjustedTo,enabled:this.showTooltip&&!this.range||this.followerEnabledIndexSet.has(u),teleportDisabled:this.adjustedTo===Me.tdkey,placement:this.mergedPlacement,containerClass:this.namespace},{default:()=>o(Dt,{name:"fade-in-scale-up-transition",appear:this.isMounted,css:this.shouldKeepTooltipTransition(u),onEnter:()=>{this.followerEnabledIndexSet.add(u)},onAfterLeave:()=>{this.followerEnabledIndexSet.delete(u)}},{default:()=>{var h;return c?((h=this.indicatorOnRender)===null||h===void 0||h.call(this),o("div",{class:[`${a}-slider-handle-indicator`,this.indicatorThemeClass,`${a}-slider-handle-indicator--${this.mergedPlacement}`],style:this.indicatorCssVars},typeof w=="function"?w(d):d)):null}})})]})})),this.marks?o("div",{class:`${a}-slider-marks`},this.markInfos.map(d=>o("div",{key:d.key,class:`${a}-slider-mark`,style:d.style},typeof d.label=="function"?d.label():d.label))):null))}}),ee={tasks:e=>ie.get("/work/tasks",{params:e}).then(a=>a.data),task:e=>ie.get(`/work/tasks/${e}`).then(a=>a.data),createTask:(e,a)=>ie.post("/work/tasks",e,a).then(p=>p.data),updateTask:(e,a,p)=>ie.patch(`/work/tasks/${e}`,a,p).then(w=>w.data),deleteTask:(e,a)=>ie.delete(`/work/tasks/${e}`,{headers:{"If-Match":String(a)}}),taskTags:()=>ie.get("/work/tags").then(e=>e.data)},Dr=[{label:"未完成",value:"未完成"},{label:"已完成",value:"已完成"}];function Ir(){return{keyword:"",tags:[],status:null}}function Se(e){const a=[],p=new Set;for(const w of e.split(/[,，]/)){const d=w.trim();d===""||p.has(d)||(p.add(d),a.push(d))}return a}function lt(e){return Se(e.join(",")).join(",")}function Ye(e){const a={};return e.keyword.trim()&&(a.keyword=e.keyword.trim()),e.tags.length>0&&(a.tags=lt(e.tags)),e.status&&(a.status=e.status),a}function Pr(e){const a=String(e.status??"");return{keyword:String(e.keyword??""),tags:Se(String(e.tags??"")),status:a==="未完成"||a==="已完成"?a:null}}function Mr(e){return`${Math.min(100,Math.max(0,Math.round(e)))}%`}const _r={class:"progress-field"},Nr={class:"modal-footer"},Vr={class:"modal-footer-left"},Fr={class:"modal-footer-right"},Wr=oe({__name:"WorkTaskFormModal",props:{show:{type:Boolean},taskId:{default:null},readonly:{type:Boolean,default:!1}},emits:["update:show","saved"],setup(e,{emit:a}){const p=e,w=a,d=ir(),u=sr(),c=P(()=>p.taskId!==null&&p.taskId!==void 0),h=V(null),R=V(!1),I=V(!1),T=Yt(),B=V(!1),b=V([]),$=V(!1),C=V([]),m=V(1),s=Nt({name:"",steps:"",start:null,end:null,owner:"",progress:0,remark:"",tags:[]}),M={name:{required:!0,message:"请输入工作任务",trigger:["input","blur"]}},{changedCount:F,isDirty:E,markClean:W}=Zt(()=>({name:s.name,steps:s.steps,start:s.start,end:s.end,owner:s.owner,progress:s.progress,remark:s.remark,tags:[...s.tags],image_ids:b.value.map(f=>f.id)})),{requestClose:_}=er({isDirty:()=>!p.readonly&&E.value,close:()=>{G()}});function H(){Object.assign(s,{name:"",steps:"",start:null,end:null,owner:"",progress:0,remark:"",tags:[]}),b.value=[],m.value=1,T.reset(),W(),h.value?.restoreValidation()}function U(f){Object.assign(s,{name:f.name,steps:f.steps??"",start:qe(f.start_date),end:qe(f.end_date),owner:f.owner??"",progress:f.progress,remark:f.remark??"",tags:Se(f.tags)}),b.value=[...f.images],m.value=f.version}async function q(){try{C.value=(await ee.taskTags()).map(f=>({label:f,value:f}))}catch{}}async function J(){R.value=!0,H();try{await q(),c.value&&p.taskId!==null&&p.taskId!==void 0&&U(await ee.task(p.taskId)),W()}catch(f){d.error(f instanceof Error?f.message:"加载任务失败")}finally{R.value=!1}}Ie(()=>p.show,f=>{f&&J()});function G(){w("update:show",!1)}const ue=P(()=>{const f=new Set(C.value.map(z=>String(z.value)));return[...s.tags.filter(z=>!f.has(z)).map(z=>({label:z,value:z})),...C.value]});function ae(){return{name:s.name.trim(),steps:s.steps.trim()||null,start_date:s.start===null?null:He(s.start),end_date:s.end===null?null:He(s.end),owner:s.owner.trim()||null,progress:s.progress??0,remark:s.remark.trim()||null,tags:lt(s.tags),image_ids:b.value.map(f=>f.id)}}async function g(){try{await h.value?.validate()}catch{return}if(s.start!==null&&s.end!==null&&s.end<s.start){d.error("完成时间不能早于开始时间");return}I.value=!0;try{if(c.value&&p.taskId!==null&&p.taskId!==void 0){const f=await ee.task(p.taskId);await ee.updateTask(p.taskId,{...ae(),version:f.version},Ee(T.current())),d.success("保存成功")}else await ee.createTask(ae(),Ee(T.current())),d.success("新增成功");T.reset(),W(),w("saved"),G()}catch(f){d.error(f instanceof Error?f.message:"保存失败")}finally{I.value=!1}}function y(){const f=p.taskId;f!=null&&u.warning({draggable:!0,title:"确认删除任务",content:`确定删除“${s.name}”吗？删除后不可恢复。`,positiveText:"确认删除",negativeText:"取消",onPositiveClick:async()=>{B.value=!0;try{await ee.deleteTask(f,m.value),d.success("任务已删除"),w("saved"),G()}catch(k){return d.error(k instanceof Error?k.message:"删除失败"),!1}finally{B.value=!1}return!0}})}return(f,k)=>(de(),xe(Qt,{show:e.show,detail:e.readonly,title:e.readonly?"任务详情":c.value?"编辑任务":"新增任务","modal-width":"min(760px, calc(100vw - 24px))","onUpdate:show":G,onClose:i(_),onMaskClick:i(_),onEsc:i(_)},{footer:S(()=>[L("div",Nr,[L("div",Vr,[c.value&&!e.readonly?(de(),xe(i(re),{key:0,type:"error",ghost:"",loading:B.value,onClick:y},{default:S(()=>[...k[12]||(k[12]=[te(" 删除 ",-1)])]),_:1},8,["loading"])):Qe("",!0)]),L("div",Fr,[e.readonly?(de(),xe(i(re),{key:0,onClick:G},{default:S(()=>[...k[13]||(k[13]=[te("关闭",-1)])]),_:1})):(de(),Je(_t,{key:1},[v(i(re),{onClick:G},{default:S(()=>[...k[14]||(k[14]=[te("取消",-1)])]),_:1}),v(i(re),{type:"primary",loading:I.value,disabled:$.value,onClick:g},{default:S(()=>[te(Mt(c.value?`保存修改（${i(F)} 项）`:"保存"),1)]),_:1},8,["loading","disabled"])],64))])])]),default:S(()=>[v(i(ur),{ref_key:"formRef",ref:h,model:s,rules:M,"label-placement":"top",size:"small",disabled:R.value||e.readonly},{default:S(()=>[v(i(dr),{cols:2,"x-gap":20,"y-gap":20},{default:S(()=>[v(i(K),{span:2},{default:S(()=>[v(i(Y),{label:"工作任务",path:"name"},{default:S(()=>[v(i(ce),{value:s.name,"onUpdate:value":k[0]||(k[0]=z=>s.name=z),type:"textarea",autosize:{minRows:1,maxRows:3},maxlength:"500","show-count":"",placeholder:"如：311区域流量计未试运"},null,8,["value"])]),_:1})]),_:1}),v(i(K),{span:2},{default:S(()=>[v(i(Y),{label:"事项或步骤"},{default:S(()=>[v(i(ce),{value:s.steps,"onUpdate:value":k[1]||(k[1]=z=>s.steps=z),type:"textarea",autosize:{minRows:2,maxRows:5},maxlength:"1000",placeholder:"这一步要做什么、有什么注意事项"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:S(()=>[v(i(Y),{label:"开始时间"},{default:S(()=>[v(i(Ge),{value:s.start,"onUpdate:value":k[2]||(k[2]=z=>s.start=z),type:"date",clearable:"",class:"full-width"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:S(()=>[v(i(Y),{label:"完成时间"},{default:S(()=>[v(i(Ge),{value:s.end,"onUpdate:value":k[3]||(k[3]=z=>s.end=z),type:"date",clearable:"",class:"full-width"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:S(()=>[v(i(Y),{label:"责任人"},{default:S(()=>[v(i(ce),{value:s.owner,"onUpdate:value":k[4]||(k[4]=z=>s.owner=z),maxlength:"255",placeholder:"如：王杰，李刚，方向清"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:S(()=>[v(i(Y),{label:"完成度"},{default:S(()=>[L("div",_r,[v(i(Br),{value:s.progress,"onUpdate:value":k[5]||(k[5]=z=>s.progress=z),min:0,max:100,step:1},null,8,["value"]),v(i(cr),{value:s.progress,"onUpdate:value":k[6]||(k[6]=z=>s.progress=z),min:0,max:100,"show-button":!1,class:"progress-number"},null,8,["value"]),k[11]||(k[11]=L("span",{class:"progress-suffix"},"%",-1))])]),_:1})]),_:1}),v(i(K),{span:2},{default:S(()=>[v(i(Y),{label:"备注"},{default:S(()=>[v(i(ce),{value:s.remark,"onUpdate:value":k[7]||(k[7]=z=>s.remark=z),type:"textarea",autosize:{minRows:2,maxRows:5},maxlength:"1000",placeholder:"处理结果、待办事项等"},null,8,["value"])]),_:1})]),_:1}),v(i(K),{span:2},{default:S(()=>[v(i(Y),{label:"标签"},{default:S(()=>[v(i(_e),{value:s.tags,"onUpdate:value":k[8]||(k[8]=z=>s.tags=z),options:ue.value,multiple:"",filterable:"",tag:"",clearable:"","max-tag-count":8,placeholder:"选择已有标签或直接输入新标签，回车添加"},null,8,["value","options"])]),_:1})]),_:1}),v(i(K),{span:2},{default:S(()=>[v(i(Y),{label:"图片附件"},{default:S(()=>[v(Jt,{files:b.value,"onUpdate:files":k[9]||(k[9]=z=>b.value=z),busy:$.value,"onUpdate:busy":k[10]||(k[10]=z=>$.value=z),disabled:e.readonly},null,8,["files","busy","disabled"])]),_:1})]),_:1})]),_:1})]),_:1},8,["model","disabled"])]),_:1},8,["show","detail","title","onClose","onMaskClick","onEsc"]))}}),jr=nt(Wr,[["__scopeId","data-v-4f53eeb9"]]),Or={class:"page"},Ur={class:"filter-field"},Ar={class:"filter-field"},Er={class:"filter-field"},Hr=oe({__name:"WorkTasksView",setup(e){const a=qt(),p=P(()=>a.can("work:write")),w=pr(),d=V(!1),u=V(!1),c=V(null),h=V([]),{items:R,total:I,page:T,pageSize:B,loading:b,filters:$,pageSizeOptions:C,query:m,changePage:s,changePageSize:M,resetFilters:F}=gr({fetch:(g,y)=>ee.tasks({page:y.page,page_size:y.page_size,...Ye(g)}),initialFilters:Ir,rollbackEmptyPage:!0,urlSync:{routeName:"work-tasks",fromQuery:g=>Pr(g.query),toQuery:g=>Ye(g)}}),E=P(()=>[$.keyword.trim()||null,$.tags.length>0?"tags":null,$.status].filter(g=>g!==null&&g!=="").length),W=[{key:"index",label:"序号",column:{title:"序号",key:"index",width:64,render:(g,y)=>(T.value-1)*B.value+y+1}},{key:"name",label:"工作任务",column:{title:"工作任务",key:"name",minWidth:220,ellipsis:{tooltip:!0}}},{key:"steps",label:"事项或步骤",column:{title:"事项或步骤",key:"steps",minWidth:200,ellipsis:{tooltip:!0},render:g=>g.steps||"—"}},{key:"start_date",label:"开始时间",column:{title:"开始时间",key:"start_date",width:De.date,render:g=>g.start_date||"—"}},{key:"end_date",label:"完成时间",column:{title:"完成时间",key:"end_date",width:De.date,render:g=>g.end_date||"—"}},{key:"owner",label:"责任人",column:{title:"责任人",key:"owner",width:De.person,ellipsis:{tooltip:!0},render:g=>g.owner||"—"}},{key:"progress",label:"完成度",column:{title:"完成度",key:"progress",width:150,render:g=>o("div",{class:"progress-cell"},[o($r,{type:"line",percentage:Math.min(100,Math.max(0,g.progress)),height:6,showIndicator:!1,status:g.progress>=100?"success":"default"}),o("span",{class:"progress-text"},Mr(g.progress))])}},{key:"remark",label:"备注",column:{title:"备注",key:"remark",minWidth:180,ellipsis:{tooltip:!0},render:g=>g.remark||"—"}},{key:"tags",label:"标签",column:{title:"标签",key:"tags",width:180,render:g=>{const y=Se(g.tags);return y.length===0?"—":o("div",{class:"action-row"},y.map(f=>o(hr,{size:"small",bordered:!1,type:"info"},{default:()=>f})))}}},{key:"images",label:"图片",column:{title:"图片",key:"images",width:140,render:g=>o(Kt,{images:g.images})}}],_=V(W.map(g=>g.key)),H=W.map(g=>({label:g.label,value:g.key})),U=P(()=>fr(W.filter(g=>_.value.includes(g.key)).map(g=>g.column)));async function q(){try{h.value=(await ee.taskTags()).map(g=>({label:g,value:g}))}catch{}}function J(){c.value=null,u.value=!0}function G(g){c.value=g.id,u.value=!0}function ue(g){return{style:"cursor: pointer",onMousedown:w.onMouseDown,onClick:y=>{w.shouldIgnore(y)||G(g)}}}async function ae(){await m(),await q()}return Vt(q),(g,y)=>(de(),Je("div",Or,[v(Xt,{expanded:d.value,"onUpdate:expanded":y[4]||(y[4]=f=>d.value=f),"active-count":E.value},{actions:S(()=>[v(Gt,{value:_.value,options:i(H),"storage-key":"work.work-tasks.visible-columns.v1","onUpdate:value":y[3]||(y[3]=f=>_.value=f)},null,8,["value","options"])]),buttons:S(()=>[p.value?(de(),xe(i(re),{key:0,type:"primary",onClick:J},{default:S(()=>[...y[9]||(y[9]=[te("新增任务",-1)])]),_:1})):Qe("",!0),v(i(re),{onClick:i(F)},{default:S(()=>[...y[10]||(y[10]=[te("重置",-1)])]),_:1},8,["onClick"]),v(i(re),{type:"primary",onClick:i(m)},{default:S(()=>[...y[11]||(y[11]=[te("查询",-1)])]),_:1},8,["onClick"])]),default:S(()=>[L("label",Ur,[y[6]||(y[6]=L("span",null,"关键词",-1)),v(i(ce),{value:i($).keyword,"onUpdate:value":y[0]||(y[0]=f=>i($).keyword=f),placeholder:"工作任务 / 事项或步骤 / 责任人 / 备注 / 标签，可用 | 分隔",clearable:"",onKeyup:Ft(i(m),["enter"])},null,8,["value","onKeyup"])]),L("label",Ar,[y[7]||(y[7]=L("span",null,"标签",-1)),v(i(_e),{value:i($).tags,"onUpdate:value":y[1]||(y[1]=f=>i($).tags=f),options:h.value,multiple:"",filterable:"",clearable:"","max-tag-count":3,placeholder:"可多选，命中任意一个即可"},null,8,["value","options"])]),L("label",Er,[y[8]||(y[8]=L("span",null,"完成状态",-1)),v(i(_e),{value:i($).status,"onUpdate:value":y[2]||(y[2]=f=>i($).status=f),options:i(Dr),placeholder:"不限",clearable:""},null,8,["value","options"])])]),_:1},8,["expanded","active-count"]),v(Lt,{"storage-key":"work/work-tasks",columns:U.value,data:i(R),loading:i(b),"row-key":f=>f.id,"row-props":ue,pagination:{page:i(T),pageSize:i(B),total:i(I),pageSizes:i(C)},"onUpdate:page":i(s),"onUpdate:pageSize":i(M)},null,8,["columns","data","loading","row-key","pagination","onUpdate:page","onUpdate:pageSize"]),v(jr,{show:u.value,"onUpdate:show":y[5]||(y[5]=f=>u.value=f),"task-id":c.value,readonly:!p.value,onSaved:ae},null,8,["show","task-id","readonly"])]))}}),Jo=nt(Hr,[["__scopeId","data-v-a736b1ef"]]);export{Jo as default};
