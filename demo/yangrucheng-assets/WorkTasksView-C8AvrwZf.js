import{j as oe,k as o,c as P,ae as Bt,q as Dt,r as V,w as Ie,b as It,x as Be,t as Pt,S as xe,U as $,L as i,Q as se,V as v,W as L,h as te,Y as Qe,R as Je,X as Mt,F as _t,G as Nt,d as Vt,a6 as Ft}from"./vendor-vue-Di_EGS4a.js";import{H as Wt,M as Ze,am as et,an as tt,ao as rt,ap as ot,aq as jt,l as Q,o as l,q as N,e as at,x as Ce,z as Pe,ab as Ue,t as be,ar as Ae,ah as Ot,ai as Ut,as as At,at as Et,w as Ht,D as ye,au as we,av as ke,ad as le,B as re,_ as nt,u as qt}from"./index-Dh0H3gQF.js";import{C as Gt}from"./ColumnVisibilityPicker-jjHE7HWN.js";import{D as Lt}from"./DataTable-zIlMQbfp.js";import{_ as Xt}from"./FilterPanel.vue_vue_type_script_setup_true_lang-DcWircoG.js";import{I as Kt}from"./ImageThumbnails-C1ph3A0J.js";import{s as Ee,u as Yt}from"./useSubmitKey-CZvE9TNC.js";import{_ as Qt}from"./FormSurface.vue_vue_type_script_setup_true_lang-zY2XJQE_.js";import{I as Jt}from"./ImageUploader-JBDKHUU8.js";import{a as He,d as qe}from"./time-BL2ZSDRG.js";import{u as Zt,a as er}from"./useFormDiff-Bg5hdbLS.js";import{B as tr,a as rr,b as or,u as Me}from"./Popover-gWPzYVsG.js";import{a as ar,u as nr}from"./use-message-uAKwhaEl.js";import{s as lr,p as ir}from"./_common-DIbeQW2r.js";import{u as sr}from"./composables-BKZrp0Xh.js";import{N as dr,a as K}from"./Grid-CRLS4kml.js";import{a as Y,_ as ur}from"./FormItem-DDxN_PUL.js";import{_ as ce}from"./Input-Oa8UPf8J.js";import{_ as Ge}from"./DatePicker-_h_b0xSY.js";import{N as cr}from"./InputNumber-XlBFC8NV.js";import{_ as _e}from"./Select-CArKE73M.js";import{t as De,p as fr}from"./table-CdGB4khp.js";import{u as pr}from"./usePagedTable-DdaSe6z7.js";import{c as gr}from"./tableRowNavigation-D1nTqGi5.js";import{f as ie}from"./format-length-B-p6aW7q.js";import{N as hr}from"./Tag-BXGNHWgX.js";import"./Checkbox-LTO81rqY.js";import"./light-B_8PTBq8.js";import"./PersistentDataTable.vue_vue_type_script_setup_true_lang-CXEnBUeN.js";import"./light-B0cBhzZP.js";import"./light-CFTktHcV.js";import"./light-C_4ZSYWY.js";import"./light-DmEURkhZ.js";import"./light-B9BJrCE-.js";import"./light-8CW-7Wmt.js";import"./light-DKSehg6C.js";import"./light-ByaIuaMY.js";import"./Tooltip-v6IhXeKH.js";import"./get-GVzG2ofw.js";import"./Dropdown-yEfx2_Sq.js";import"./Icon-BwPiPW5C.js";import"./light-DHS2_bjp.js";import"./use-keyboard-C57IslO6.js";import"./get-slot-Bk_rJcZu.js";import"./Selection-DenhWVgs.js";import"./cssr-B3KBmsfP.js";import"./Empty-DbTRmVBF.js";import"./use-locale-BSW2XugP.js";import"./Forward-D2HtWBxg.js";import"./download-C2161hUv.js";import"./useBackToTop-DjGN7oa9.js";import"./FilterExpandButton-CeLsgn8D.js";import"./image-BjbBZkSZ.js";import"./files-C3IRoT0n.js";import"./light-BAawnZdl.js";import"./light-D53x0e1t.js";import"./Add-C0DQIDW7.js";import"./routeQuery-Brz7hMRF.js";import"./useListRefresh-Dem9V3NA.js";import"./_common-5fSvgue4.js";function mr(e){const a="rgba(0, 0, 0, .85)",p="0 2px 8px 0 rgba(0, 0, 0, 0.12)",{railColor:y,primaryColor:d,baseColor:u,cardColor:f,modalColor:h,popoverColor:R,borderRadius:D,fontSize:T,opacityDisabled:I}=e;return Object.assign(Object.assign({},lr),{fontSize:T,markFontSize:T,railColor:y,railColorHover:y,fillColor:d,fillColorHover:d,opacityDisabled:I,handleColor:"#FFF",dotColor:f,dotColorModal:h,dotColorPopover:R,handleBoxShadow:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowHover:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowActive:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",handleBoxShadowFocus:"0 1px 4px 0 rgba(0, 0, 0, 0.3), inset 0 0 1px 0 rgba(0, 0, 0, 0.05)",indicatorColor:a,indicatorBoxShadow:p,indicatorTextColor:u,indicatorBorderRadius:D,dotBorder:`2px solid ${y}`,dotBorderActive:`2px solid ${d}`,dotBoxShadow:""})}const vr={common:Wt,self:mr},br={success:o(ot,null),error:o(rt,null),warning:o(tt,null),info:o(et,null)},yr=oe({name:"ProgressCircle",props:{clsPrefix:{type:String,required:!0},status:{type:String,required:!0},strokeWidth:{type:Number,required:!0},fillColor:[String,Object],railColor:String,railStyle:[String,Object],percentage:{type:Number,default:0},offsetDegree:{type:Number,default:0},showIndicator:{type:Boolean,required:!0},indicatorTextColor:String,unit:String,viewBoxWidth:{type:Number,required:!0},gapDegree:{type:Number,required:!0},gapOffsetDegree:{type:Number,default:0}},setup(e,{slots:a}){const p=P(()=>{const u="gradient",{fillColor:f}=e;return typeof f=="object"?`${u}-${jt(JSON.stringify(f))}`:u});function y(u,f,h,R){const{gapDegree:D,viewBoxWidth:T,strokeWidth:I}=e,b=50,z=0,C=b,m=0,s=2*b,M=50+I/2,F=`M ${M},${M} m ${z},${C}
      a ${b},${b} 0 1 1 ${m},${-s}
      a ${b},${b} 0 1 1 ${-m},${s}`,E=Math.PI*2*b,W={stroke:R==="rail"?h:typeof e.fillColor=="object"?`url(#${p.value})`:h,strokeDasharray:`${Math.min(u,100)/100*(E-D)}px ${T*8}px`,strokeDashoffset:`-${D/2}px`,transformOrigin:f?"center":void 0,transform:f?`rotate(${f}deg)`:void 0};return{pathString:F,pathStyle:W}}const d=()=>{const u=typeof e.fillColor=="object",f=u?e.fillColor.stops[0]:"",h=u?e.fillColor.stops[1]:"";return u&&o("defs",null,o("linearGradient",{id:p.value,x1:"0%",y1:"100%",x2:"100%",y2:"0%"},o("stop",{offset:"0%","stop-color":f}),o("stop",{offset:"100%","stop-color":h})))};return()=>{const{fillColor:u,railColor:f,strokeWidth:h,offsetDegree:R,status:D,percentage:T,showIndicator:I,indicatorTextColor:b,unit:z,gapOffsetDegree:C,clsPrefix:m}=e,{pathString:s,pathStyle:M}=y(100,0,f,"rail"),{pathString:F,pathStyle:E}=y(T,R,u,"fill"),W=100+h;return o("div",{class:`${m}-progress-content`,role:"none"},o("div",{class:`${m}-progress-graph`,"aria-hidden":!0},o("div",{class:`${m}-progress-graph-circle`,style:{transform:C?`rotate(${C}deg)`:void 0}},o("svg",{viewBox:`0 0 ${W} ${W}`},d(),o("g",null,o("path",{class:`${m}-progress-graph-circle-rail`,d:s,"stroke-width":h,"stroke-linecap":"round",fill:"none",style:M})),o("g",null,o("path",{class:[`${m}-progress-graph-circle-fill`,T===0&&`${m}-progress-graph-circle-fill--empty`],d:F,"stroke-width":h,"stroke-linecap":"round",fill:"none",style:E}))))),I?o("div",null,a.default?o("div",{class:`${m}-progress-custom-content`,role:"none"},a.default()):D!=="default"?o("div",{class:`${m}-progress-icon`,"aria-hidden":!0},o(Ze,{clsPrefix:m},{default:()=>br[D]})):o("div",{class:`${m}-progress-text`,style:{color:b},role:"none"},o("span",{class:`${m}-progress-text__percentage`},T),o("span",{class:`${m}-progress-text__unit`},z))):null)}}}),wr={success:o(ot,null),error:o(rt,null),warning:o(tt,null),info:o(et,null)},kr=oe({name:"ProgressLine",props:{clsPrefix:{type:String,required:!0},percentage:{type:Number,default:0},railColor:String,railStyle:[String,Object],fillColor:[String,Object],status:{type:String,required:!0},indicatorPlacement:{type:String,required:!0},indicatorTextColor:String,unit:{type:String,default:"%"},processing:{type:Boolean,required:!0},showIndicator:{type:Boolean,required:!0},height:[String,Number],railBorderRadius:[String,Number],fillBorderRadius:[String,Number]},setup(e,{slots:a}){const p=P(()=>ie(e.height)),y=P(()=>{var f,h;return typeof e.fillColor=="object"?`linear-gradient(to right, ${(f=e.fillColor)===null||f===void 0?void 0:f.stops[0]} , ${(h=e.fillColor)===null||h===void 0?void 0:h.stops[1]})`:e.fillColor}),d=P(()=>e.railBorderRadius!==void 0?ie(e.railBorderRadius):e.height!==void 0?ie(e.height,{c:.5}):""),u=P(()=>e.fillBorderRadius!==void 0?ie(e.fillBorderRadius):e.railBorderRadius!==void 0?ie(e.railBorderRadius):e.height!==void 0?ie(e.height,{c:.5}):"");return()=>{const{indicatorPlacement:f,railColor:h,railStyle:R,percentage:D,unit:T,indicatorTextColor:I,status:b,showIndicator:z,processing:C,clsPrefix:m}=e;return o("div",{class:`${m}-progress-content`,role:"none"},o("div",{class:`${m}-progress-graph`,"aria-hidden":!0},o("div",{class:[`${m}-progress-graph-line`,{[`${m}-progress-graph-line--indicator-${f}`]:!0}]},o("div",{class:`${m}-progress-graph-line-rail`,style:[{backgroundColor:h,height:p.value,borderRadius:d.value},R]},o("div",{class:[`${m}-progress-graph-line-fill`,C&&`${m}-progress-graph-line-fill--processing`],style:{maxWidth:`${e.percentage}%`,background:y.value,height:p.value,lineHeight:p.value,borderRadius:u.value}},f==="inside"?o("div",{class:`${m}-progress-graph-line-indicator`,style:{color:I}},a.default?a.default():`${D}${T}`):null)))),z&&f==="outside"?o("div",null,a.default?o("div",{class:`${m}-progress-custom-content`,style:{color:I},role:"none"},a.default()):b==="default"?o("div",{role:"none",class:`${m}-progress-icon ${m}-progress-icon--as-text`,style:{color:I}},D,T):o("div",{class:`${m}-progress-icon`,"aria-hidden":!0},o(Ze,{clsPrefix:m},{default:()=>wr[b]}))):null)}}});function Le(e,a,p=100){return`m ${p/2} ${p/2-e} a ${e} ${e} 0 1 1 0 ${2*e} a ${e} ${e} 0 1 1 0 -${2*e}`}const xr=oe({name:"ProgressMultipleCircle",props:{clsPrefix:{type:String,required:!0},viewBoxWidth:{type:Number,required:!0},percentage:{type:Array,default:[0]},strokeWidth:{type:Number,required:!0},circleGap:{type:Number,required:!0},showIndicator:{type:Boolean,required:!0},fillColor:{type:Array,default:()=>[]},railColor:{type:Array,default:()=>[]},railStyle:{type:Array,default:()=>[]}},setup(e,{slots:a}){const p=P(()=>e.percentage.map((u,f)=>`${Math.PI*u/100*(e.viewBoxWidth/2-e.strokeWidth/2*(1+2*f)-e.circleGap*f)*2}, ${e.viewBoxWidth*8}`)),y=(d,u)=>{const f=e.fillColor[u],h=typeof f=="object"?f.stops[0]:"",R=typeof f=="object"?f.stops[1]:"";return typeof e.fillColor[u]=="object"&&o("linearGradient",{id:`gradient-${u}`,x1:"100%",y1:"0%",x2:"0%",y2:"100%"},o("stop",{offset:"0%","stop-color":h}),o("stop",{offset:"100%","stop-color":R}))};return()=>{const{viewBoxWidth:d,strokeWidth:u,circleGap:f,showIndicator:h,fillColor:R,railColor:D,railStyle:T,percentage:I,clsPrefix:b}=e;return o("div",{class:`${b}-progress-content`,role:"none"},o("div",{class:`${b}-progress-graph`,"aria-hidden":!0},o("div",{class:`${b}-progress-graph-circle`},o("svg",{viewBox:`0 0 ${d} ${d}`},o("defs",null,I.map((z,C)=>y(z,C))),I.map((z,C)=>o("g",{key:C},o("path",{class:`${b}-progress-graph-circle-rail`,d:Le(d/2-u/2*(1+2*C)-f*C,u,d),"stroke-width":u,"stroke-linecap":"round",fill:"none",style:[{strokeDashoffset:0,stroke:D[C]},T[C]]}),o("path",{class:[`${b}-progress-graph-circle-fill`,z===0&&`${b}-progress-graph-circle-fill--empty`],d:Le(d/2-u/2*(1+2*C)-f*C,u,d),"stroke-width":u,"stroke-linecap":"round",fill:"none",style:{strokeDasharray:p.value[C],strokeDashoffset:0,stroke:typeof R[C]=="object"?`url(#gradient-${C})`:R[C]}})))))),h&&a.default?o("div",null,o("div",{class:`${b}-progress-text`},a.default())):null)}}}),Cr=Q([l("progress",{display:"inline-block"},[l("progress-icon",`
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
 `)]),Sr=Object.assign(Object.assign({},Ce.props),{processing:Boolean,type:{type:String,default:"line"},gapDegree:Number,gapOffsetDegree:Number,status:{type:String,default:"default"},railColor:[String,Array],railStyle:[String,Array],color:[String,Array,Object],viewBoxWidth:{type:Number,default:100},strokeWidth:{type:Number,default:7},percentage:[Number,Array],unit:{type:String,default:"%"},showIndicator:{type:Boolean,default:!0},indicatorPosition:{type:String,default:"outside"},indicatorPlacement:{type:String,default:"outside"},indicatorTextColor:String,circleGap:{type:Number,default:1},height:Number,borderRadius:[String,Number],fillBorderRadius:[String,Number],offsetDegree:Number}),$r=oe({name:"Progress",props:Sr,setup(e){const a=P(()=>e.indicatorPlacement||e.indicatorPosition),p=P(()=>{if(e.gapDegree||e.gapDegree===0)return e.gapDegree;if(e.type==="dashboard")return 75}),{mergedClsPrefixRef:y,inlineThemeDisabled:d}=at(e),u=Ce("Progress","-progress",Cr,ir,e,y),f=P(()=>{const{status:R}=e,{common:{cubicBezierEaseInOut:D},self:{fontSize:T,fontSizeCircle:I,railColor:b,railHeight:z,iconSizeCircle:C,iconSizeLine:m,textColorCircle:s,textColorLineInner:M,textColorLineOuter:F,lineBgProcessing:E,fontWeightCircle:W,[Ue("iconColor",R)]:_,[Ue("fillColor",R)]:H}}=u.value;return{"--n-bezier":D,"--n-fill-color":H,"--n-font-size":T,"--n-font-size-circle":I,"--n-font-weight-circle":W,"--n-icon-color":_,"--n-icon-size-circle":C,"--n-icon-size-line":m,"--n-line-bg-processing":E,"--n-rail-color":b,"--n-rail-height":z,"--n-text-color-circle":s,"--n-text-color-line-inner":M,"--n-text-color-line-outer":F}}),h=d?Pe("progress",P(()=>e.status[0]),f,e):void 0;return{mergedClsPrefix:y,mergedIndicatorPlacement:a,gapDeg:p,cssVars:d?void 0:f,themeClass:h?.themeClass,onRender:h?.onRender}},render(){const{type:e,cssVars:a,indicatorTextColor:p,showIndicator:y,status:d,railColor:u,railStyle:f,color:h,percentage:R,viewBoxWidth:D,strokeWidth:T,mergedIndicatorPlacement:I,unit:b,borderRadius:z,fillBorderRadius:C,height:m,processing:s,circleGap:M,mergedClsPrefix:F,gapDeg:E,gapOffsetDegree:W,themeClass:_,$slots:H,onRender:U}=this;return U?.(),o("div",{class:[_,`${F}-progress`,`${F}-progress--${e}`,`${F}-progress--${d}`],style:a,"aria-valuemax":100,"aria-valuemin":0,"aria-valuenow":R,role:e==="circle"||e==="line"||e==="dashboard"?"progressbar":"none"},e==="circle"||e==="dashboard"?o(yr,{clsPrefix:F,status:d,showIndicator:y,indicatorTextColor:p,railColor:u,fillColor:h,railStyle:f,offsetDegree:this.offsetDegree,percentage:R,viewBoxWidth:D,strokeWidth:T,gapDegree:E===void 0?e==="dashboard"?75:0:E,gapOffsetDegree:W,unit:b},H):e==="line"?o(kr,{clsPrefix:F,status:d,showIndicator:y,indicatorTextColor:p,railColor:u,fillColor:h,railStyle:f,percentage:R,processing:s,indicatorPlacement:I,unit:b,fillBorderRadius:C,railBorderRadius:z,height:m},H):e==="multiple-circle"?o(xr,{clsPrefix:F,strokeWidth:T,railColor:u,fillColor:h,railStyle:f,viewBoxWidth:D,percentage:R,showIndicator:y,circleGap:M},H):null)}}),zr=Q([l("slider",`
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
 `),Ae()]),Ot(l("slider",[l("slider-dot","background-color: var(--n-dot-color-modal);")])),Ut(l("slider",[l("slider-dot","background-color: var(--n-dot-color-popover);")]))]);function Xe(e){return window.TouchEvent&&e instanceof window.TouchEvent}function Ke(){const e=new Map,a=p=>y=>{e.set(p,y)};return Bt(()=>{e.clear()}),[e,a]}const Rr=0,Tr=Object.assign(Object.assign({},Ce.props),{to:Me.propTo,defaultValue:{type:[Number,Array],default:0},marks:Object,disabled:{type:Boolean,default:void 0},formatTooltip:Function,keyboard:{type:Boolean,default:!0},min:{type:Number,default:0},max:{type:Number,default:100},step:{type:[Number,String],default:1},range:Boolean,value:[Number,Array],placement:String,showTooltip:{type:Boolean,default:void 0},tooltip:{type:Boolean,default:!0},vertical:Boolean,reverse:Boolean,"onUpdate:value":[Function,Array],onUpdateValue:[Function,Array],onDragstart:[Function],onDragend:[Function]}),Br=oe({name:"Slider",props:Tr,slots:Object,setup(e){const{mergedClsPrefixRef:a,namespaceRef:p,inlineThemeDisabled:y}=at(e),d=Ce("Slider","-slider",zr,vr,e,a),u=V(null),[f,h]=Ke(),[R,D]=Ke(),T=V(new Set),I=Et(e),{mergedDisabledRef:b}=I,z=P(()=>{const{step:t}=e;if(Number(t)<=0||t==="mark")return 0;const r=t.toString();let n=0;return r.includes(".")&&(n=r.length-r.indexOf(".")-1),n}),C=V(e.defaultValue),m=Pt(e,"value"),s=ar(m,C),M=P(()=>{const{value:t}=s;return(e.range?t:[t]).map(Fe)}),F=P(()=>M.value.length>2),E=P(()=>e.placement===void 0?e.vertical?"right":"top":e.placement),W=P(()=>{const{marks:t}=e;return t?Object.keys(t).map(Number.parseFloat):null}),_=V(-1),H=V(-1),U=V(-1),q=V(!1),J=V(!1),G=P(()=>{const{vertical:t,reverse:r}=e;return t?r?"top":"bottom":r?"right":"left"}),de=P(()=>{if(F.value)return;const t=M.value,r=fe(e.range?Math.min(...t):e.min),n=fe(e.range?Math.max(...t):t[0]),{value:x}=G;return e.vertical?{[x]:`${r}%`,height:`${n-r}%`}:{[x]:`${r}%`,width:`${n-r}%`}}),ue=P(()=>{const t=[],{marks:r}=e;if(r){const n=M.value.slice();n.sort((A,O)=>A-O);const{value:x}=G,{value:B}=F,{range:j}=e,X=B?()=>!1:A=>j?A>=n[0]&&A<=n[n.length-1]:A<=n[0];for(const A of Object.keys(r)){const O=Number(A);t.push({active:X(O),key:O,label:r[A],style:{[x]:`${fe(O)}%`}})}}return t});function g(t,r){const n=fe(t),{value:x}=G;return{[x]:`${n}%`,zIndex:r===_.value?1:0}}function k(t){return e.showTooltip||U.value===t||_.value===t&&q.value}function c(t){return q.value?!(_.value===t&&H.value===t):!0}function w(t){var r;~t&&(_.value=t,(r=f.get(t))===null||r===void 0||r.focus())}function S(){R.forEach((t,r)=>{k(r)&&t.syncPosition()})}function Ne(t){const{"onUpdate:value":r,onUpdateValue:n}=e,{nTriggerFormInput:x,nTriggerFormChange:B}=I;n&&ye(n,t),r&&ye(r,t),C.value=t,x(),B()}function Ve(t){const{range:r}=e;if(r){if(Array.isArray(t)){const{value:n}=M;t.join()!==n.join()&&Ne(t)}}else Array.isArray(t)||M.value[0]!==t&&Ne(t)}function $e(t,r){if(e.range){const n=M.value.slice();n.splice(r,1,t),Ve(n)}else Ve(t)}function ze(t,r,n){const x=n!==void 0;n||(n=t-r>0?1:-1);const B=W.value||[],{step:j}=e;if(j==="mark"){const O=pe(t,B.concat(r),x?n:void 0);return O?O.value:r}if(j<=0)return r;const{value:X}=z;let A;if(x){const O=Number((r/j).toFixed(X)),Z=Math.floor(O),Re=O>Z?Z:Z-1,Te=O<Z?Z:Z+1;A=pe(r,[Number((Re*j).toFixed(X)),Number((Te*j).toFixed(X)),...B],n)}else{const O=st(t);A=pe(t,[...B,O])}return A?Fe(A.value):r}function Fe(t){return Math.min(e.max,Math.max(e.min,t))}function fe(t){const{max:r,min:n}=e;return(t-n)/(r-n)*100}function it(t){const{max:r,min:n}=e;return n+(r-n)*t}function st(t){const{step:r,min:n}=e;if(Number(r)<=0||r==="mark")return t;const x=Math.round((t-n)/r)*r+n;return Number(x.toFixed(z.value))}function pe(t,r=W.value,n){if(!r?.length)return null;let x=null,B=-1;for(;++B<r.length;){const j=r[B]-t,X=Math.abs(j);(n===void 0||j*n>0)&&(x===null||X<x.distance)&&(x={index:B,distance:X,value:r[B]})}return x}function We(t){const r=u.value;if(!r)return;const n=Xe(t)?t.touches[0]:t,x=r.getBoundingClientRect();let B;return e.vertical?B=(x.bottom-n.clientY)/x.height:B=(n.clientX-x.left)/x.width,e.reverse&&(B=1-B),it(B)}function dt(t){if(b.value||!e.keyboard)return;const{vertical:r,reverse:n}=e;switch(t.key){case"ArrowUp":t.preventDefault(),ge(r&&n?-1:1);break;case"ArrowRight":t.preventDefault(),ge(!r&&n?-1:1);break;case"ArrowDown":t.preventDefault(),ge(r&&n?1:-1);break;case"ArrowLeft":t.preventDefault(),ge(!r&&n?1:-1);break}}function ge(t){const r=_.value;if(r===-1)return;const{step:n}=e,x=M.value[r],B=Number(n)<=0||n==="mark"?x:x+n*t;$e(ze(B,x,t>0?1:-1),r)}function ut(t){var r,n;if(b.value||!Xe(t)&&t.button!==Rr)return;const x=We(t);if(x===void 0)return;const B=M.value.slice(),j=e.range?(n=(r=pe(x,B))===null||r===void 0?void 0:r.index)!==null&&n!==void 0?n:-1:0;j!==-1&&(t.preventDefault(),w(j),ct(),$e(ze(x,M.value[j]),j))}function ct(){q.value||(q.value=!0,e.onDragstart&&ye(e.onDragstart),we("touchend",document,ve),we("mouseup",document,ve),we("touchmove",document,me),we("mousemove",document,me))}function he(){q.value&&(q.value=!1,e.onDragend&&ye(e.onDragend),ke("touchend",document,ve),ke("mouseup",document,ve),ke("touchmove",document,me),ke("mousemove",document,me))}function me(t){const{value:r}=_;if(!q.value||r===-1){he();return}const n=We(t);n!==void 0&&$e(ze(n,M.value[r]),r)}function ve(){he()}function ft(t){_.value=t,b.value||(U.value=t)}function pt(t){_.value===t&&(_.value=-1,he()),U.value===t&&(U.value=-1)}function gt(t){U.value=t}function ht(t){U.value===t&&(U.value=-1)}Ie(_,(t,r)=>{Be(()=>H.value=r)}),Ie(s,()=>{if(e.marks){if(J.value)return;J.value=!0,Be(()=>{J.value=!1})}Be(S)}),It(()=>{he()});const je=P(()=>{const{self:{markFontSize:t,railColor:r,railColorHover:n,fillColor:x,fillColorHover:B,handleColor:j,opacityDisabled:X,dotColor:A,dotColorModal:O,handleBoxShadow:Z,handleBoxShadowHover:Re,handleBoxShadowActive:Te,handleBoxShadowFocus:mt,dotBorder:vt,dotBoxShadow:bt,railHeight:yt,railWidthVertical:wt,handleSize:kt,dotHeight:xt,dotWidth:Ct,dotBorderRadius:St,fontSize:$t,dotBorderActive:zt,dotColorPopover:Rt},common:{cubicBezierEaseInOut:Tt}}=d.value;return{"--n-bezier":Tt,"--n-dot-border":vt,"--n-dot-border-active":zt,"--n-dot-border-radius":St,"--n-dot-box-shadow":bt,"--n-dot-color":A,"--n-dot-color-modal":O,"--n-dot-color-popover":Rt,"--n-dot-height":xt,"--n-dot-width":Ct,"--n-fill-color":x,"--n-fill-color-hover":B,"--n-font-size":$t,"--n-handle-box-shadow":Z,"--n-handle-box-shadow-active":Te,"--n-handle-box-shadow-focus":mt,"--n-handle-box-shadow-hover":Re,"--n-handle-color":j,"--n-handle-size":kt,"--n-opacity-disabled":X,"--n-rail-color":r,"--n-rail-color-hover":n,"--n-rail-height":yt,"--n-rail-width-vertical":wt,"--n-mark-font-size":t}}),ae=y?Pe("slider",void 0,je,e):void 0,Oe=P(()=>{const{self:{fontSize:t,indicatorColor:r,indicatorBoxShadow:n,indicatorTextColor:x,indicatorBorderRadius:B}}=d.value;return{"--n-font-size":t,"--n-indicator-border-radius":B,"--n-indicator-box-shadow":n,"--n-indicator-color":r,"--n-indicator-text-color":x}}),ne=y?Pe("slider-indicator",void 0,Oe,e):void 0;return{mergedClsPrefix:a,namespace:p,uncontrolledValue:C,mergedValue:s,mergedDisabled:b,mergedPlacement:E,isMounted:Ht(),adjustedTo:Me(e),dotTransitionDisabled:J,markInfos:ue,isShowTooltip:k,shouldKeepTooltipTransition:c,handleRailRef:u,setHandleRefs:h,setFollowerRefs:D,fillStyle:de,getHandleStyle:g,activeIndex:_,arrifiedValues:M,followerEnabledIndexSet:T,handleRailMouseDown:ut,handleHandleFocus:ft,handleHandleBlur:pt,handleHandleMouseEnter:gt,handleHandleMouseLeave:ht,handleRailKeyDown:dt,indicatorCssVars:y?void 0:Oe,indicatorThemeClass:ne?.themeClass,indicatorOnRender:ne?.onRender,cssVars:y?void 0:je,themeClass:ae?.themeClass,onRender:ae?.onRender}},render(){var e;const{mergedClsPrefix:a,themeClass:p,formatTooltip:y}=this;return(e=this.onRender)===null||e===void 0||e.call(this),o("div",{class:[`${a}-slider`,p,{[`${a}-slider--disabled`]:this.mergedDisabled,[`${a}-slider--active`]:this.activeIndex!==-1,[`${a}-slider--with-mark`]:this.marks,[`${a}-slider--vertical`]:this.vertical,[`${a}-slider--reverse`]:this.reverse}],style:this.cssVars,onKeydown:this.handleRailKeyDown,onMousedown:this.handleRailMouseDown,onTouchstart:this.handleRailMouseDown},o("div",{class:`${a}-slider-rail`},o("div",{class:`${a}-slider-rail__fill`,style:this.fillStyle}),this.marks?o("div",{class:[`${a}-slider-dots`,this.dotTransitionDisabled&&`${a}-slider-dots--transition-disabled`]},this.markInfos.map(d=>o("div",{key:d.key,class:[`${a}-slider-dot`,{[`${a}-slider-dot--active`]:d.active}],style:d.style}))):null,o("div",{ref:"handleRailRef",class:`${a}-slider-handles`},this.arrifiedValues.map((d,u)=>{const f=this.isShowTooltip(u);return o(tr,null,{default:()=>[o(rr,null,{default:()=>o("div",{ref:this.setHandleRefs(u),class:`${a}-slider-handle-wrapper`,tabindex:this.mergedDisabled?-1:0,role:"slider","aria-valuenow":d,"aria-valuemin":this.min,"aria-valuemax":this.max,"aria-orientation":this.vertical?"vertical":"horizontal","aria-disabled":this.disabled,style:this.getHandleStyle(d,u),onFocus:()=>{this.handleHandleFocus(u)},onBlur:()=>{this.handleHandleBlur(u)},onMouseenter:()=>{this.handleHandleMouseEnter(u)},onMouseleave:()=>{this.handleHandleMouseLeave(u)}},At(this.$slots.thumb,()=>[o("div",{class:`${a}-slider-handle`})]))}),this.tooltip&&o(or,{ref:this.setFollowerRefs(u),show:f,to:this.adjustedTo,enabled:this.showTooltip&&!this.range||this.followerEnabledIndexSet.has(u),teleportDisabled:this.adjustedTo===Me.tdkey,placement:this.mergedPlacement,containerClass:this.namespace},{default:()=>o(Dt,{name:"fade-in-scale-up-transition",appear:this.isMounted,css:this.shouldKeepTooltipTransition(u),onEnter:()=>{this.followerEnabledIndexSet.add(u)},onAfterLeave:()=>{this.followerEnabledIndexSet.delete(u)}},{default:()=>{var h;return f?((h=this.indicatorOnRender)===null||h===void 0||h.call(this),o("div",{class:[`${a}-slider-handle-indicator`,this.indicatorThemeClass,`${a}-slider-handle-indicator--${this.mergedPlacement}`],style:this.indicatorCssVars},typeof y=="function"?y(d):d)):null}})})]})})),this.marks?o("div",{class:`${a}-slider-marks`},this.markInfos.map(d=>o("div",{key:d.key,class:`${a}-slider-mark`,style:d.style},typeof d.label=="function"?d.label():d.label))):null))}}),ee={tasks:e=>le.get("/work/tasks",{params:e}).then(a=>a.data),task:e=>le.get(`/work/tasks/${e}`).then(a=>a.data),createTask:(e,a)=>le.post("/work/tasks",e,a).then(p=>p.data),updateTask:(e,a,p)=>le.patch(`/work/tasks/${e}`,a,p).then(y=>y.data),deleteTask:(e,a)=>le.delete(`/work/tasks/${e}`,{headers:{"If-Match":String(a)}}),taskTags:()=>le.get("/work/tags").then(e=>e.data)},Dr=[{label:"未完成",value:"未完成"},{label:"已完成",value:"已完成"}];function Ir(){return{keyword:"",tags:[],status:null}}function Se(e){const a=[],p=new Set;for(const y of e.split(/[,，]/)){const d=y.trim();d===""||p.has(d)||(p.add(d),a.push(d))}return a}function lt(e){return Se(e.join(",")).join(",")}function Ye(e){const a={};return e.keyword.trim()&&(a.keyword=e.keyword.trim()),e.tags.length>0&&(a.tags=lt(e.tags)),e.status&&(a.status=e.status),a}function Pr(e){const a=String(e.status??"");return{keyword:String(e.keyword??""),tags:Se(String(e.tags??"")),status:a==="未完成"||a==="已完成"?a:null}}function Mr(e){return`${Math.min(100,Math.max(0,Math.round(e)))}%`}const _r={class:"progress-field"},Nr={class:"modal-footer"},Vr={class:"modal-footer-left"},Fr={class:"modal-footer-right"},Wr=oe({__name:"WorkTaskFormModal",props:{show:{type:Boolean},taskId:{default:null},readonly:{type:Boolean,default:!1}},emits:["update:show","saved"],setup(e,{emit:a}){const p=e,y=a,d=nr(),u=sr(),f=P(()=>p.taskId!==null&&p.taskId!==void 0),h=V(null),R=V(!1),D=V(!1),T=Yt(),I=V(!1),b=V([]),z=V(!1),C=V([]),m=V(1),s=Nt({name:"",steps:"",start:null,end:null,owner:"",progress:0,remark:"",tags:[]}),M={name:{required:!0,message:"请输入工作任务",trigger:["input","blur"]}},{changedCount:F,isDirty:E,markClean:W}=Zt(()=>({name:s.name,steps:s.steps,start:s.start,end:s.end,owner:s.owner,progress:s.progress,remark:s.remark,tags:[...s.tags],image_ids:b.value.map(c=>c.id)})),{requestClose:_}=er({isDirty:()=>!p.readonly&&E.value,close:()=>{G()}});function H(){Object.assign(s,{name:"",steps:"",start:null,end:null,owner:"",progress:0,remark:"",tags:[]}),b.value=[],m.value=1,T.reset(),W(),h.value?.restoreValidation()}function U(c){Object.assign(s,{name:c.name,steps:c.steps??"",start:qe(c.start_date),end:qe(c.end_date),owner:c.owner??"",progress:c.progress,remark:c.remark??"",tags:Se(c.tags)}),b.value=[...c.images],m.value=c.version}async function q(){try{C.value=(await ee.taskTags()).map(c=>({label:c,value:c}))}catch{}}async function J(){R.value=!0,H();try{await q(),f.value&&p.taskId!==null&&p.taskId!==void 0&&U(await ee.task(p.taskId)),W()}catch(c){d.error(c instanceof Error?c.message:"加载任务失败")}finally{R.value=!1}}Ie(()=>p.show,c=>{c&&J()});function G(){y("update:show",!1)}const de=P(()=>{const c=new Set(C.value.map(S=>String(S.value)));return[...s.tags.filter(S=>!c.has(S)).map(S=>({label:S,value:S})),...C.value]});function ue(){return{name:s.name.trim(),steps:s.steps.trim()||null,start_date:s.start===null?null:He(s.start),end_date:s.end===null?null:He(s.end),owner:s.owner.trim()||null,progress:s.progress??0,remark:s.remark.trim()||null,tags:lt(s.tags),image_ids:b.value.map(c=>c.id)}}async function g(){try{await h.value?.validate()}catch{return}if(s.start!==null&&s.end!==null&&s.end<s.start){d.error("完成时间不能早于开始时间");return}D.value=!0;try{const c=ue();if(f.value&&p.taskId!==null&&p.taskId!==void 0){const w=await ee.task(p.taskId),S={...c,version:w.version};await ee.updateTask(p.taskId,S,Ee(T.current(S))),d.success("保存成功")}else await ee.createTask(c,Ee(T.current(c))),d.success("新增成功");T.reset(),W(),y("saved"),G()}catch(c){d.error(c instanceof Error?c.message:"保存失败")}finally{D.value=!1}}function k(){const c=p.taskId;c!=null&&u.warning({draggable:!0,title:"确认删除任务",content:`确定删除“${s.name}”吗？删除后不可恢复。`,positiveText:"确认删除",negativeText:"取消",onPositiveClick:async()=>{I.value=!0;try{await ee.deleteTask(c,m.value),d.success("任务已删除"),y("saved"),G()}catch(w){return d.error(w instanceof Error?w.message:"删除失败"),!1}finally{I.value=!1}return!0}})}return(c,w)=>(se(),xe(Qt,{show:e.show,detail:e.readonly,title:e.readonly?"任务详情":f.value?"编辑任务":"新增任务","modal-width":"min(760px, calc(100vw - 24px))","onUpdate:show":G,onClose:i(_),onMaskClick:i(_),onEsc:i(_)},{footer:$(()=>[L("div",Nr,[L("div",Vr,[f.value&&!e.readonly?(se(),xe(i(re),{key:0,type:"error",ghost:"",loading:I.value,onClick:k},{default:$(()=>[...w[12]||(w[12]=[te(" 删除 ",-1)])]),_:1},8,["loading"])):Qe("",!0)]),L("div",Fr,[e.readonly?(se(),xe(i(re),{key:0,onClick:G},{default:$(()=>[...w[13]||(w[13]=[te("关闭",-1)])]),_:1})):(se(),Je(_t,{key:1},[v(i(re),{onClick:G},{default:$(()=>[...w[14]||(w[14]=[te("取消",-1)])]),_:1}),v(i(re),{type:"primary",loading:D.value,disabled:z.value,onClick:g},{default:$(()=>[te(Mt(f.value?`保存修改（${i(F)} 项）`:"保存"),1)]),_:1},8,["loading","disabled"])],64))])])]),default:$(()=>[v(i(ur),{ref_key:"formRef",ref:h,model:s,rules:M,"label-placement":"top",size:"small",disabled:R.value||e.readonly},{default:$(()=>[v(i(dr),{cols:2,"x-gap":20,"y-gap":20},{default:$(()=>[v(i(K),{span:2},{default:$(()=>[v(i(Y),{label:"工作任务",path:"name"},{default:$(()=>[v(i(ce),{value:s.name,"onUpdate:value":w[0]||(w[0]=S=>s.name=S),type:"textarea",autosize:{minRows:1,maxRows:3},maxlength:"500","show-count":"",placeholder:"如：311区域流量计未试运"},null,8,["value"])]),_:1})]),_:1}),v(i(K),{span:2},{default:$(()=>[v(i(Y),{label:"事项或步骤"},{default:$(()=>[v(i(ce),{value:s.steps,"onUpdate:value":w[1]||(w[1]=S=>s.steps=S),type:"textarea",autosize:{minRows:2,maxRows:5},maxlength:"1000",placeholder:"这一步要做什么、有什么注意事项"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:$(()=>[v(i(Y),{label:"开始时间"},{default:$(()=>[v(i(Ge),{value:s.start,"onUpdate:value":w[2]||(w[2]=S=>s.start=S),type:"date",clearable:"",class:"full-width"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:$(()=>[v(i(Y),{label:"完成时间"},{default:$(()=>[v(i(Ge),{value:s.end,"onUpdate:value":w[3]||(w[3]=S=>s.end=S),type:"date",clearable:"",class:"full-width"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:$(()=>[v(i(Y),{label:"责任人"},{default:$(()=>[v(i(ce),{value:s.owner,"onUpdate:value":w[4]||(w[4]=S=>s.owner=S),maxlength:"255",placeholder:"如：王杰，李刚，方向清"},null,8,["value"])]),_:1})]),_:1}),v(i(K),null,{default:$(()=>[v(i(Y),{label:"完成度"},{default:$(()=>[L("div",_r,[v(i(Br),{value:s.progress,"onUpdate:value":w[5]||(w[5]=S=>s.progress=S),min:0,max:100,step:1},null,8,["value"]),v(i(cr),{value:s.progress,"onUpdate:value":w[6]||(w[6]=S=>s.progress=S),min:0,max:100,"show-button":!1,class:"progress-number"},null,8,["value"]),w[11]||(w[11]=L("span",{class:"progress-suffix"},"%",-1))])]),_:1})]),_:1}),v(i(K),{span:2},{default:$(()=>[v(i(Y),{label:"备注"},{default:$(()=>[v(i(ce),{value:s.remark,"onUpdate:value":w[7]||(w[7]=S=>s.remark=S),type:"textarea",autosize:{minRows:2,maxRows:5},maxlength:"1000",placeholder:"处理结果、待办事项等"},null,8,["value"])]),_:1})]),_:1}),v(i(K),{span:2},{default:$(()=>[v(i(Y),{label:"标签"},{default:$(()=>[v(i(_e),{value:s.tags,"onUpdate:value":w[8]||(w[8]=S=>s.tags=S),options:de.value,multiple:"",filterable:"",tag:"",clearable:"","max-tag-count":8,placeholder:"选择已有标签或直接输入新标签，回车添加"},null,8,["value","options"])]),_:1})]),_:1}),v(i(K),{span:2},{default:$(()=>[v(i(Y),{label:"图片附件"},{default:$(()=>[v(Jt,{files:b.value,"onUpdate:files":w[9]||(w[9]=S=>b.value=S),busy:z.value,"onUpdate:busy":w[10]||(w[10]=S=>z.value=S),disabled:e.readonly},null,8,["files","busy","disabled"])]),_:1})]),_:1})]),_:1})]),_:1},8,["model","disabled"])]),_:1},8,["show","detail","title","onClose","onMaskClick","onEsc"]))}}),jr=nt(Wr,[["__scopeId","data-v-3c12c384"]]),Or={class:"page"},Ur={class:"filter-field"},Ar={class:"filter-field"},Er={class:"filter-field"},Hr=oe({__name:"WorkTasksView",setup(e){const a=qt(),p=P(()=>a.can("work:write")),y=gr(),d=V(!1),u=V(!1),f=V(null),h=V([]),{items:R,total:D,page:T,pageSize:I,loading:b,filters:z,pageSizeOptions:C,query:m,changePage:s,changePageSize:M,resetFilters:F}=pr({fetch:(g,k)=>ee.tasks({page:k.page,page_size:k.page_size,...Ye(g)}),initialFilters:Ir,rollbackEmptyPage:!0,urlSync:{routeName:"work-tasks",fromQuery:g=>Pr(g.query),toQuery:g=>Ye(g)}}),E=P(()=>[z.keyword.trim()||null,z.tags.length>0?"tags":null,z.status].filter(g=>g!==null&&g!=="").length),W=[{key:"name",label:"工作任务",column:{title:"工作任务",key:"name",minWidth:220,ellipsis:{tooltip:!0}}},{key:"steps",label:"事项或步骤",column:{title:"事项或步骤",key:"steps",minWidth:200,ellipsis:{tooltip:!0},render:g=>g.steps||"—"}},{key:"start_date",label:"开始时间",column:{title:"开始时间",key:"start_date",width:De.date,render:g=>g.start_date||"—"}},{key:"end_date",label:"完成时间",column:{title:"完成时间",key:"end_date",width:De.date,render:g=>g.end_date||"—"}},{key:"owner",label:"责任人",column:{title:"责任人",key:"owner",width:De.person,ellipsis:{tooltip:!0},render:g=>g.owner||"—"}},{key:"progress",label:"完成度",column:{title:"完成度",key:"progress",width:150,render:g=>o("div",{class:"progress-cell"},[o($r,{type:"line",percentage:Math.min(100,Math.max(0,g.progress)),height:6,showIndicator:!1,status:g.progress>=100?"success":"default"}),o("span",{class:"progress-text"},Mr(g.progress))])}},{key:"remark",label:"备注",column:{title:"备注",key:"remark",minWidth:180,ellipsis:{tooltip:!0},render:g=>g.remark||"—"}},{key:"tags",label:"标签",column:{title:"标签",key:"tags",width:180,render:g=>{const k=Se(g.tags);return k.length===0?"—":o("div",{class:"action-row"},k.map(c=>o(hr,{size:"small",bordered:!1,type:"info"},{default:()=>c})))}}},{key:"images",label:"图片",column:{title:"图片",key:"images",width:140,render:g=>o(Kt,{images:g.images})}}],_=V(W.map(g=>g.key)),H=W.map(g=>({label:g.label,value:g.key})),U=P(()=>fr(W.filter(g=>_.value.includes(g.key)).map(g=>g.column)));async function q(){try{h.value=(await ee.taskTags()).map(g=>({label:g,value:g}))}catch{}}function J(){f.value=null,u.value=!0}function G(g){f.value=g.id,u.value=!0}function de(g){return{style:"cursor: pointer",onMousedown:y.onMouseDown,onClick:k=>{y.shouldIgnore(k)||G(g)}}}async function ue(){await m(),await q()}return Vt(q),(g,k)=>(se(),Je("div",Or,[v(Xt,{expanded:d.value,"onUpdate:expanded":k[4]||(k[4]=c=>d.value=c),"active-count":E.value},{actions:$(()=>[v(Gt,{value:_.value,options:i(H),"storage-key":"work.work-tasks.visible-columns.v1","onUpdate:value":k[3]||(k[3]=c=>_.value=c)},null,8,["value","options"])]),buttons:$(()=>[p.value?(se(),xe(i(re),{key:0,type:"primary",onClick:J},{default:$(()=>[...k[9]||(k[9]=[te("新增任务",-1)])]),_:1})):Qe("",!0),v(i(re),{onClick:i(F)},{default:$(()=>[...k[10]||(k[10]=[te("重置",-1)])]),_:1},8,["onClick"]),v(i(re),{type:"primary",onClick:i(m)},{default:$(()=>[...k[11]||(k[11]=[te("查询",-1)])]),_:1},8,["onClick"])]),default:$(()=>[L("label",Ur,[k[6]||(k[6]=L("span",null,"关键词",-1)),v(i(ce),{value:i(z).keyword,"onUpdate:value":k[0]||(k[0]=c=>i(z).keyword=c),placeholder:"工作任务 / 事项或步骤 / 责任人 / 备注 / 标签，可用 | 分隔",clearable:"",onKeyup:Ft(i(m),["enter"])},null,8,["value","onKeyup"])]),L("label",Ar,[k[7]||(k[7]=L("span",null,"标签",-1)),v(i(_e),{value:i(z).tags,"onUpdate:value":k[1]||(k[1]=c=>i(z).tags=c),options:h.value,multiple:"",filterable:"",clearable:"","max-tag-count":3,placeholder:"可多选，命中任意一个即可"},null,8,["value","options"])]),L("label",Er,[k[8]||(k[8]=L("span",null,"完成状态",-1)),v(i(_e),{value:i(z).status,"onUpdate:value":k[2]||(k[2]=c=>i(z).status=c),options:i(Dr),placeholder:"不限",clearable:""},null,8,["value","options"])])]),_:1},8,["expanded","active-count"]),v(Lt,{"storage-key":"work/work-tasks",columns:U.value,data:i(R),loading:i(b),"row-key":c=>c.id,"row-props":de,pagination:{page:i(T),pageSize:i(I),total:i(D),pageSizes:i(C)},"onUpdate:page":i(s),"onUpdate:pageSize":i(M)},null,8,["columns","data","loading","row-key","pagination","onUpdate:page","onUpdate:pageSize"]),v(jr,{show:u.value,"onUpdate:show":k[5]||(k[5]=c=>u.value=c),"task-id":f.value,readonly:!p.value,onSaved:ue},null,8,["show","task-id","readonly"])]))}}),Jo=nt(Hr,[["__scopeId","data-v-60485696"]]);export{Jo as default};
