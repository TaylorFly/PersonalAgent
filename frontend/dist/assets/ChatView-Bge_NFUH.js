var ka=Object.defineProperty;var Di=t=>{throw TypeError(t)};var wa=(t,e,n)=>e in t?ka(t,e,{enumerable:!0,configurable:!0,writable:!0,value:n}):t[e]=n;var W=(t,e,n)=>wa(t,typeof e!="symbol"?e+"":e,n),ya=(t,e,n)=>e.has(t)||Di("Cannot "+n);var Mi=(t,e,n)=>e.has(t)?Di("Cannot add the same private member more than once"):e instanceof WeakSet?e.add(t):e.set(t,n);var xt=(t,e,n)=>(ya(t,e,"access private method"),n);import{r as S,a as Ze,j as l,I as ge,B as xe,b as Gn,c as va,T as Ta}from"./index-BGtJyXnB.js";function Pi(t,e){return{id:String(t),title:e||"新对话",messages:[],lastEventId:0}}function zi(t,e,n=!0){const i=Number(e.id)||0;if(i&&i<=t.lastEventId)return;i&&(t.lastEventId=i);const r=e.payload||"",s=Date.parse(e.at)||Date.now(),o={id:i,type:e.type,source:e.source,at:s,content:r},c=t.messages.at(-1);switch(e.type){case"browser_preview":{if(!/^\d+\/\d+\/\d+$/.test(r))return;const[p,g,f]=r.split("/"),d=t.frame;if(d&&(BigInt(p)<BigInt(d.job)||p===d.job&&(+g<+d.epoch||g===d.epoch&&+f<=+d.seq)))return;t.frame={job:p,epoch:g,seq:f},t.pending=!0;return}case"user":{const p=t.messages.find(g=>g.type==="user"&&(i&&g.id===i||g.optimistic&&e.source!=="cron"));if(p){Object.assign(p,{id:i,at:s,optimistic:!1});return}t.pending=n;break}case"tool_call":{if(t.pending=n,r==="browser_close: {}"&&(t.frame=null),e.browser)return;const p=r.indexOf(": ");o.name=p<0?r:r.slice(0,p),p>=0&&(o.args=r.slice(p+2));break}case"tool_result":if(e.browser&&(!r.startsWith("ERROR:")||r.startsWith("ERROR: USER_REQUIRED")))return;if(!e.browser&&(c==null?void 0:c.type)==="tool_call"&&c.result===void 0){c.result=r,c.duration=Math.max(0,s-c.at);return}o.name=e.browser?"浏览器":"工具结果",o.result=r;break;case"answer":case"error":t.frame=null,t.pending=!1;break;default:return}t.messages.push(o)}function Sa(){const[t,e]=S.useState([]),[n,i]=S.useState(""),r=t.find(v=>v.id===n)||null,[s,o]=S.useState(""),[c,p]=S.useState(!0),[g,f]=S.useState(!1),d=S.useRef(new Map);S.useEffect(()=>()=>{for(const v of d.current.values())v.abort();d.current.clear()},[]);function A(v,_){v.status===401?location.replace("/login"):o(_+"："+v.message)}S.useEffect(()=>{let v=!1;return Ze.bots.list().then(_=>{if(v)return;const b=(_||[]).map(w=>Pi(w.id,w.name));e(b)}).catch(_=>A(_,"加载列表失败")).finally(()=>p(!1)),()=>{v=!0}},[]),S.useEffect(()=>{for(const[w,j]of d.current)w!==r&&!w.pending&&(j.abort(),d.current.delete(w));if(!r||d.current.has(r))return;const{id:v}=r,_=new AbortController;d.current.set(r,_);async function b(){if(!r.ready){try{const w=await Ze.bots.history(v);if(_.signal.aborted)return;for(const j of w||[])zi(r,j,!1)}catch(w){if(_.signal.aborted||(A(w,"加载历史失败"),w.status===401))return}r.ready=!0,e(w=>[...w])}for(;!_.signal.aborted;){try{await Ze.stream(v,w=>{_.signal.aborted||(zi(r,w),e(j=>[...j]))},_.signal,{afterId:r.lastEventId,onOpen(){r.disconnected&&(r.disconnected=!1,e(w=>[...w]))}})}catch(w){if(w.status===401)return A(w)}if(_.signal.aborted)return;r.frame=null,r.disconnected=!0,e(w=>[...w]),await new Promise(w=>setTimeout(w,2e3))}}b()},[r,t]);async function m(v){f(!0);try{const{id:_}=await Ze.bots.create(v),b=Pi(_,v);return b.ready=!0,e(w=>[b,...w]),i(b.id),o(""),b}catch(_){throw _.status===401&&A(_),_}finally{f(!1)}}async function k(v){var _;try{await Ze.bots.remove(v.id)}catch(b){if(b.status!==404)return A(b,"删除失败")}(_=d.current.get(v))==null||_.abort(),d.current.delete(v),e(b=>b.filter(w=>w!==v))}async function T(v){let _=r;if(!_)try{_=await m(v.slice(0,20))}catch(w){return A(w,"新建失败")}const b={type:"user",content:v,at:Date.now(),optimistic:!0};_.messages.push(b),_.pending=!0,o(""),e(w=>[...w]);try{const w=await Ze.sendMessage(_.id,v);w!=null&&w.id&&(b.id=Number(w.id),b.optimistic=!1)}catch(w){b.optimistic&&(b.optimistic=!1,b.failed=!0,_.pending=!1,e(j=>[...j])),A(w,"发送失败")}}return{sessions:t,active:r,notice:s,creating:g,loading:c||!!(r&&!r.ready),create:m,remove:k,send:T,select(v){i(v?v.id:""),o("")},stop(){Ze.bots.stop(r.id).catch(v=>A(v,"停止失败"))}}}/*! @license DOMPurify 3.5.1 | (c) Cure53 and other contributors | Released under the Apache license 2.0 and Mozilla Public License 2.0 | github.com/cure53/DOMPurify/blob/3.5.1/LICENSE */function $i(t,e){(e==null||e>t.length)&&(e=t.length);for(var n=0,i=Array(e);n<e;n++)i[n]=t[n];return i}function Aa(t,e){var n=t==null?null:typeof Symbol<"u"&&t[Symbol.iterator]||t["@@iterator"];if(Array.isArray(t)&&(n==null||n===(typeof Symbol<"u"&&[][Symbol.iterator])||n===[]["@@iterator"]))return t;if(n!=null){var i,r,s,o,c=[],p=!0,g=!1;try{if(s=(n=n.call(t)).next,e!==0)for(;!(p=(i=s.call(n)).done)&&(c.push(i.value),c.length!==e);p=!0);}catch(f){g=!0,r=f}finally{try{if(!p&&n.return!=null&&(o=n.return(),Object(o)!==o))return}finally{if(g)throw r}}return c}}function Ea(){throw new TypeError(`Invalid attempt to destructure non-iterable instance.
In order to be iterable, non-array objects must have a [Symbol.iterator]() method.`)}/*! regenerator-runtime -- Copyright (c) 2014-present, Facebook, Inc. -- license (MIT): https://github.com/babel/babel/blob/main/packages/babel-helpers/LICENSE */function Ra(t,e){return Aa(t,e)||ja(t,e)||Ea()}function ja(t,e){if(t){if(typeof t=="string")return $i(t,e);var n={}.toString.call(t).slice(8,-1);return n==="Object"&&t.constructor&&(n=t.constructor.name),n==="Map"||n==="Set"?Array.from(t):n==="Arguments"||/^(?:Ui|I)nt(?:8|16|32)(?:Clamped)?Array$/.test(n)?$i(t,e):void 0}}const _r=Object.entries,Ca=Object.keys,Bi=Object.setPrototypeOf,Na=Object.isFrozen,kr=Object.getPrototypeOf,wr=Object.getOwnPropertyDescriptor;let le=Object.freeze,ne=Object.seal,Ye=Object.create,yr=typeof Reflect<"u"&&Reflect,cn=yr.apply,Zn=yr.construct;le||(le=function(e){return e});ne||(ne=function(e){return e});cn||(cn=function(e,n){for(var i=arguments.length,r=new Array(i>2?i-2:0),s=2;s<i;s++)r[s-2]=arguments[s];return e.apply(n,r)});Zn||(Zn=function(e){for(var n=arguments.length,i=new Array(n>1?n-1:0),r=1;r<n;r++)i[r-1]=arguments[r];return new e(...i)});const fe=ee(Array.prototype.forEach),La=ee(Array.prototype.lastIndexOf),Ui=ee(Array.prototype.pop),Nt=ee(Array.prototype.push),Fi=ee(Array.prototype.slice),Oa=ee(Array.prototype.splice),_t=Array.isArray,In=ei(Set),Dn=ee(Set.prototype.add),Lt=ee(Set.prototype.has),Ia=ee(Set.prototype.delete),Da=ei(Map),qi=ee(Map.prototype.get),Hi=ee(Map.prototype.set),Fe=ee(String.prototype.toLowerCase),Mn=ee(String.prototype.toString),Ma=ee(String.prototype.match),Ot=ee(String.prototype.replace),Pn=ee(String.prototype.indexOf),Pa=ee(String.prototype.trim),za=ee(Number.prototype.toString),$a=ee(Boolean.prototype.toString),Wi=typeof BigInt>"u"?null:ee(BigInt.prototype.toString),Gi=typeof Symbol>"u"?null:ee(Symbol.prototype.toString),de=ee(Object.prototype.hasOwnProperty),It=ee(Object.prototype.toString),Ba=RegExp.prototype.test,se=function(e,n){return e instanceof RegExp&&(e.lastIndex=0),cn(Ba,e,[n])},Oe=ei(TypeError);function ee(t){return function(e){for(var n=arguments.length,i=new Array(n>1?n-1:0),r=1;r<n;r++)i[r-1]=arguments[r];return cn(t,e,i)}}function ei(t){return function(){for(var e=arguments.length,n=new Array(e),i=0;i<e;i++)n[i]=arguments[i];return Zn(t,n)}}function F(t,e){let n=arguments.length>2&&arguments[2]!==void 0?arguments[2]:Fe;if(Bi&&Bi(t,null),!_t(e))return t;let i=e.length;for(;i--;){let r=e[i];if(typeof r=="string"){const s=n(r);s!==r&&(Na(e)||(e[i]=s),r=s)}t[r]=!0}return t}function Ua(t){for(let e=0;e<t.length;e++)de(t,e)||(t[e]=null);return t}function un(t){const e=Ye(null);for(const i of _r(t)){var n=Ra(i,2);const r=n[0],s=n[1];de(t,r)&&(_t(s)?e[r]=Ua(s):s&&typeof s=="object"&&s.constructor===Object?e[r]=un(s):e[r]=s)}return e}function Pt(t){const e=Ye(null),n=Ca(t);let i=n.length;for(;i--;)e[n[i]]=t[n[i]];return e}function Fa(t){switch(typeof t){case"string":return t;case"number":return za(t);case"boolean":return $a(t);case"bigint":return Wi?Wi(t):"0";case"symbol":return Gi?Gi(t):"Symbol()";case"undefined":return It(t);case"function":case"object":{if(t===null)return It(t);const e=t,n=Se(e,"toString");if(typeof n=="function"){const i=n(e);return typeof i=="string"?i:It(i)}return It(t)}default:return It(t)}}function Se(t,e){for(;t!==null;){const i=wr(t,e);if(i){if(i.get)return ee(i.get);if(typeof i.value=="function")return ee(i.value)}t=kr(t)}function n(){return null}return n}function qa(t,e){for(;t!==null;){const n=wr(t,e);if(n)return n.get?ee(n.get):null;t=kr(t)}return null}function Ha(t){if(!t)return!1;try{return se(t,""),!0}catch{return!1}}const Zi=le(["a","abbr","acronym","address","area","article","aside","audio","b","bdi","bdo","big","blink","blockquote","body","br","button","canvas","caption","center","cite","code","col","colgroup","content","data","datalist","dd","decorator","del","details","dfn","dialog","dir","div","dl","dt","element","em","fieldset","figcaption","figure","font","footer","form","h1","h2","h3","h4","h5","h6","head","header","hgroup","hr","html","i","img","input","ins","kbd","label","legend","li","main","map","mark","marquee","menu","menuitem","meter","nav","nobr","ol","optgroup","option","output","p","picture","pre","progress","q","rp","rt","ruby","s","samp","search","section","select","shadow","slot","small","source","spacer","span","strike","strong","style","sub","summary","sup","table","tbody","td","template","textarea","tfoot","th","thead","time","tr","track","tt","u","ul","var","video","wbr"]),zn=le(["svg","a","altglyph","altglyphdef","altglyphitem","animatecolor","animatemotion","animatetransform","circle","clippath","defs","desc","ellipse","filter","font","g","glyph","glyphref","hkern","image","line","lineargradient","marker","mask","metadata","mpath","path","pattern","polygon","polyline","radialgradient","rect","stop","style","switch","symbol","text","textpath","title","tref","tspan","view","vkern"]),$n=le(["feBlend","feColorMatrix","feComponentTransfer","feComposite","feConvolveMatrix","feDiffuseLighting","feDisplacementMap","feDistantLight","feDropShadow","feFlood","feFuncA","feFuncB","feFuncG","feFuncR","feGaussianBlur","feImage","feMerge","feMergeNode","feMorphology","feOffset","fePointLight","feSpecularLighting","feSpotLight","feTile","feTurbulence"]),Wa=le(["animate","color-profile","cursor","discard","font-face","font-face-format","font-face-name","font-face-src","font-face-uri","foreignobject","hatch","hatchpath","mesh","meshgradient","meshpatch","meshrow","missing-glyph","script","set","solidcolor","unknown","use"]),Bn=le(["math","menclose","merror","mfenced","mfrac","mglyph","mi","mlabeledtr","mmultiscripts","mn","mo","mover","mpadded","mphantom","mroot","mrow","ms","mspace","msqrt","mstyle","msub","msup","msubsup","mtable","mtd","mtext","mtr","munder","munderover","mprescripts"]),Ga=le(["maction","maligngroup","malignmark","mlongdiv","mscarries","mscarry","msgroup","mstack","msline","msrow","semantics","annotation","annotation-xml","mprescripts","none"]),Yi=le(["#text"]),Vi=le(["accept","action","align","alt","autocapitalize","autocomplete","autopictureinpicture","autoplay","background","bgcolor","border","capture","cellpadding","cellspacing","checked","cite","class","clear","color","cols","colspan","command","commandfor","controls","controlslist","coords","crossorigin","datetime","decoding","default","dir","disabled","disablepictureinpicture","disableremoteplayback","download","draggable","enctype","enterkeyhint","exportparts","face","for","headers","height","hidden","high","href","hreflang","id","inert","inputmode","integrity","ismap","kind","label","lang","list","loading","loop","low","max","maxlength","media","method","min","minlength","multiple","muted","name","nonce","noshade","novalidate","nowrap","open","optimum","part","pattern","placeholder","playsinline","popover","popovertarget","popovertargetaction","poster","preload","pubdate","radiogroup","readonly","rel","required","rev","reversed","role","rows","rowspan","spellcheck","scope","selected","shape","size","sizes","slot","span","srclang","start","src","srcset","step","style","summary","tabindex","title","translate","type","usemap","valign","value","width","wrap","xmlns"]),Un=le(["accent-height","accumulate","additive","alignment-baseline","amplitude","ascent","attributename","attributetype","azimuth","basefrequency","baseline-shift","begin","bias","by","class","clip","clippathunits","clip-path","clip-rule","color","color-interpolation","color-interpolation-filters","color-profile","color-rendering","cx","cy","d","dx","dy","diffuseconstant","direction","display","divisor","dominant-baseline","dur","edgemode","elevation","end","exponent","fill","fill-opacity","fill-rule","filter","filterunits","flood-color","flood-opacity","font-family","font-size","font-size-adjust","font-stretch","font-style","font-variant","font-weight","fx","fy","g1","g2","glyph-name","glyphref","gradientunits","gradienttransform","height","href","id","image-rendering","in","in2","intercept","k","k1","k2","k3","k4","kerning","keypoints","keysplines","keytimes","lang","lengthadjust","letter-spacing","kernelmatrix","kernelunitlength","lighting-color","local","marker-end","marker-mid","marker-start","markerheight","markerunits","markerwidth","maskcontentunits","maskunits","max","mask","mask-type","media","method","mode","min","name","numoctaves","offset","operator","opacity","order","orient","orientation","origin","overflow","paint-order","path","pathlength","patterncontentunits","patterntransform","patternunits","pointer-events","points","preservealpha","preserveaspectratio","primitiveunits","r","rx","ry","radius","refx","refy","repeatcount","repeatdur","restart","result","rotate","scale","seed","shape-rendering","slope","specularconstant","specularexponent","spreadmethod","startoffset","stddeviation","stitchtiles","stop-color","stop-opacity","stroke-dasharray","stroke-dashoffset","stroke-linecap","stroke-linejoin","stroke-miterlimit","stroke-opacity","stroke","stroke-width","style","surfacescale","systemlanguage","tabindex","tablevalues","targetx","targety","transform","transform-origin","text-anchor","text-decoration","text-orientation","text-rendering","textlength","type","u1","u2","unicode","values","vector-effect","viewbox","visibility","version","vert-adv-y","vert-origin-x","vert-origin-y","width","word-spacing","wrap","writing-mode","xchannelselector","ychannelselector","x","x1","x2","xmlns","y","y1","y2","z","zoomandpan"]),Xi=le(["accent","accentunder","align","bevelled","close","columnalign","columnlines","columnspacing","columnspan","denomalign","depth","dir","display","displaystyle","encoding","fence","frame","height","href","id","largeop","length","linethickness","lquote","lspace","mathbackground","mathcolor","mathsize","mathvariant","maxsize","minsize","movablelimits","notation","numalign","open","rowalign","rowlines","rowspacing","rowspan","rspace","rquote","scriptlevel","scriptminsize","scriptsizemultiplier","selection","separator","separators","stretchy","subscriptshift","supscriptshift","symmetric","voffset","width","xmlns"]),an=le(["xlink:href","xml:id","xlink:title","xml:space","xmlns:xlink"]),Za=ne(/{{[\w\W]*|^[\w\W]*}}/g),Ya=ne(/<%[\w\W]*|^[\w\W]*%>/g),Va=ne(/\${[\w\W]*/g),Ki=ne(/{{|}}|\${|<%|%>/),Xa=ne(/[^\t\n\f\r ]/),Qi=ne(/\u0000/g),Ka=ne(/^data-[\-\w.\u00B7-\uFFFF]+$/),Qa=ne(/^aria-[\-\w]+$/),Ji=ne(/^(?:(?:(?:f|ht)tps?|mailto|tel|callto|sms|cid|xmpp|matrix):|[^a-z]|[a-z+.\-]+(?:[^a-z+.\-:]|$))/i),Ja=ne(/^(?:\w+script|data):/i),es=ne(/[\u0000-\u0020\u00A0\u1680\u180E\u2000-\u2029\u205F\u3000]/g),ts=ne(/^html$/i),ns=ne(/^[a-z][.\w]*(-[.\w]+)+$/i),Fn=ne(/<[/\w!]/g),is=ne(/<[/\w]/g),rs=ne(/<[/\w]|^-?>|--!?>|<!-$/g),as=ne(/<\/no(script|embed|frames)/i),er=ne(/\/>/i),ss=ne(/((--!?|])>)|<\/(style|script|title|xmp|textarea|noscript|iframe|noembed|noframes)/i),os=ne(/^[\r\n\t ]+/),J={element:1,text:3,processingInstruction:7,comment:8,document:9,documentFragment:11},ls=le(F({},["style","script","xmp","iframe","noembed","noframes","plaintext","noscript"])),cs=le(F({},["textarea","title"])),us=le(F({},["area","base","basefont","bgsound","br","col","embed","frame","hr","img","input","keygen","link","meta","param","source","track","wbr"])),ps=function(){return typeof window>"u"?null:window},ds=function(e,n){if(typeof e!="object"||typeof e.createPolicy!="function")return null;let i=null;const r="data-tt-policy-suffix";n&&n.hasAttribute(r)&&(i=n.getAttribute(r));const s="dompurify"+(i?"#"+i:"");try{return e.createPolicy(s,{createHTML(o){return o},createScriptURL(o){return o}})}catch{return console.warn("TrustedTypes policy "+s+" could not be created."),null}},tr=function(){return{afterSanitizeAttributes:[],afterSanitizeElements:[],afterSanitizeShadowDOM:[],beforeSanitizeAttributes:[],beforeSanitizeElements:[],beforeSanitizeShadowDOM:[],uponSanitizeAttribute:[],uponSanitizeElement:[],uponSanitizeShadowNode:[]}},We=function(e,n,i,r){return de(e,n)&&_t(e[n])?F(r.base?Pt(r.base):{},e[n],r.transform):i},qn=function(e,n,i){const r=de(e,n)?e[n]:void 0;return r&&typeof r=="object"?un(r):i};function vr(){let t=arguments.length>0&&arguments[0]!==void 0?arguments[0]:ps();const e=y=>vr(y);if(e.version="3.5.1",e.removed=[],!t||!t.document||t.document.nodeType!==J.document||!t.Element)return e.isSupported=!1,e;let n=t.document;const i=n,r=i.currentScript,s=t.HTMLTemplateElement,o=t.Node,c=t.Element,p=t.NodeFilter,g=t.DOMParser,f=t.MutationObserver,d=t.trustedTypes,A=c.prototype,m=Se(A,"remove"),k=Se(A,"removeChild"),T=Se(A,"removeAttributeNode"),v=Se(A,"nextSibling"),_=Se(A,"childNodes"),b=Se(A,"parentNode"),w=Se(A,"shadowRoot"),j=Se(A,"attributes"),L=o&&o.prototype?Se(o.prototype,"nodeType"):null,D=o&&o.prototype?Se(o.prototype,"nodeName"):null,X=o&&o.prototype?Se(o.prototype,"ownerDocument"):null,P=function(a){return L?L(a):a.nodeType},M=function(a){return D?D(a):a.nodeName},C=qa(A,"namespaceURI"),Y=function(a){return C?C(a):a.namespaceURI},ae=function(a){return P(a)===J.element?j(a):null};if(typeof s=="function"){const y=n.createElement("template");y.content&&y.content.ownerDocument&&(n=y.content.ownerDocument)}let $,oe="",he,be=!1,z=0;const B=function(){if(z>0)throw Oe('A configured TRUSTED_TYPES_POLICY callback (createHTML or createScriptURL) must not call DOMPurify.sanitize, as that causes infinite recursion. Do not pass a policy whose callbacks wrap DOMPurify as TRUSTED_TYPES_POLICY; see the "DOMPurify and Trusted Types" section of the README.')},H=function(a){B(),z++;try{return $.createHTML(a)}finally{z--}},_e=function(a){return $&&_n?H(a):a},we=function(a){B(),z++;try{return $.createScriptURL(a)}finally{z--}},ye=function(){return be||(he=ds(d,r),be=!0),he},U=n,ie=U.implementation,ce=U.createNodeIterator,ve=U.createDocumentFragment,qe=U.getElementsByTagName,mn=i.importNode;let te=tr();e.isSupported=typeof _r=="function"&&typeof b=="function"&&ie&&ie.createHTMLDocument!==void 0;const gn=Za,xn=Ya,Ut=Va,Ft=Ka,qt=Qa,vt=Ja,Ht=es,De=ns;let Wt=Ji,V=null;const Tt=F({},[...Zi,...zn,...$n,...Bn,...Yi]);let K=null;const Me=F({},[...Vi,...Un,...Xi,...an]);let Te=null,Ve=null,R=null;const Z=Object.seal(Ye(null,{tagCheck:{writable:!0,configurable:!1,enumerable:!0,value:null},attributeCheck:{writable:!0,configurable:!1,enumerable:!0,value:null}}));let ct=!0,Xe=!0,St=!1,ut=!0,ke=!1,Ke=!0,Qe=!1,Gt=!1,Zt=null,Yt=null,bn=!1,pt=!1,Vt=!1,_n=!1,di=!0,hi=!1;const fi="user-content-";let kn=!0,wn=!1,Pe=null,Je=null,dt=!1,et=null;const mi=F({},["annotation-xml","audio","colgroup","desc","foreignobject","head","iframe","math","mi","mn","mo","ms","mtext","noembed","noframes","noscript","plaintext","script","selectedcontent","style","svg","template","thead","title","video","xmp"]);let gi=null;const xi=F({},["audio","video","img","source","image","track"]);let bi=null;const _i=F({},["alt","class","for","id","label","name","pattern","placeholder","role","summary","title","value","style","xmlns"]),Xt="http://www.w3.org/1998/Math/MathML",Kt="http://www.w3.org/2000/svg",Ae="http://www.w3.org/1999/xhtml";let ht=Ae,yn=!1,ki=null;const Fr=F({},[Xt,Kt,Ae],Mn),qr=le(F({},["mi","mo","mn","ms","mtext"]));let vn=null;const Hr=le(F({},["annotation-xml"]));let Tn=null;const Wr=le(Ye(null)),Gr=F({},["title","style","font","a","script"]);let ft=null;const Zr=["application/xhtml+xml","text/html"],Yr="text/html";let re=null,At=null,Qt=null;const Vr=n.createElement("form"),wi=function(a){return a instanceof RegExp||a instanceof Function},Jt=function(){let a=arguments.length>0&&arguments[0]!==void 0?arguments[0]:{};(!a||typeof a!="object")&&(a={}),a=un(a),ft=Zr.indexOf(a.PARSER_MEDIA_TYPE)===-1?Yr:a.PARSER_MEDIA_TYPE,re=ft==="application/xhtml+xml"?Mn:Fe,V=We(a,"ALLOWED_TAGS",Tt,{transform:re}),K=We(a,"ALLOWED_ATTR",Me,{transform:re}),ki=We(a,"ALLOWED_NAMESPACES",Fr,{transform:Mn}),bi=We(a,"ADD_URI_SAFE_ATTR",_i,{transform:re,base:_i}),gi=We(a,"ADD_DATA_URI_TAGS",xi,{transform:re,base:xi}),et=We(a,"FORBID_CONTENTS",mi,{transform:re}),Ve=We(a,"FORBID_TAGS",Ye(null),{transform:re}),R=We(a,"FORBID_ATTR",Ye(null),{transform:re}),dt=de(a,"USE_PROFILES")?a.USE_PROFILES&&typeof a.USE_PROFILES=="object"?un(a.USE_PROFILES):a.USE_PROFILES:!1,ct=a.ALLOW_ARIA_ATTR!==!1,Xe=a.ALLOW_DATA_ATTR!==!1,St=a.ALLOW_UNKNOWN_PROTOCOLS||!1,ut=a.ALLOW_SELF_CLOSE_IN_ATTR!==!1,ke=a.SAFE_FOR_TEMPLATES||!1,Ke=a.SAFE_FOR_XML!==!1,Qe=a.WHOLE_DOCUMENT||!1,pt=a.RETURN_DOM||!1,Vt=a.RETURN_DOM_FRAGMENT||!1,_n=a.RETURN_TRUSTED_TYPE||!1,bn=a.FORCE_BODY||!1,di=a.SANITIZE_DOM!==!1,hi=a.SANITIZE_NAMED_PROPS||!1,kn=a.KEEP_CONTENT!==!1,wn=a.IN_PLACE||!1,Wt=Ha(a.ALLOWED_URI_REGEXP)?a.ALLOWED_URI_REGEXP:Ji,ht=typeof a.NAMESPACE=="string"?a.NAMESPACE:Ae,vn=qn(a,"MATHML_TEXT_INTEGRATION_POINTS",qr),Tn=qn(a,"HTML_INTEGRATION_POINTS",Hr);const u=qn(a,"CUSTOM_ELEMENT_HANDLING",Wr);if(Te=Ye(null),de(u,"tagNameCheck")&&wi(u.tagNameCheck)&&(Te.tagNameCheck=u.tagNameCheck),de(u,"attributeNameCheck")&&wi(u.attributeNameCheck)&&(Te.attributeNameCheck=u.attributeNameCheck),de(u,"allowCustomizedBuiltInElements")&&typeof u.allowCustomizedBuiltInElements=="boolean"&&(Te.allowCustomizedBuiltInElements=u.allowCustomizedBuiltInElements),ne(Te),ke&&(Xe=!1),Vt&&(pt=!0),dt&&((de(a,"ALLOWED_TAGS")||de(a,"ALLOWED_ATTR"))&&typeof console<"u"&&typeof console.warn=="function"&&console.warn("DOMPurify: USE_PROFILES overrides ALLOWED_TAGS and ALLOWED_ATTR. Do not use these options together."),V=F({},Yi),K=Ye(null),dt.html===!0&&(F(V,Zi),F(K,Vi)),dt.svg===!0&&(F(V,zn),F(K,Un),F(K,an)),dt.svgFilters===!0&&(F(V,$n),F(K,Un),F(K,an)),dt.mathMl===!0&&(F(V,Bn),F(K,Xi),F(K,an))),Z.tagCheck=null,Z.attributeCheck=null,de(a,"ADD_TAGS")&&(typeof a.ADD_TAGS=="function"?Z.tagCheck=a.ADD_TAGS:_t(a.ADD_TAGS)&&(V===Tt&&(V=Pt(V)),F(V,a.ADD_TAGS,re))),de(a,"ADD_ATTR")&&(typeof a.ADD_ATTR=="function"?Z.attributeCheck=a.ADD_ATTR:_t(a.ADD_ATTR)&&(K===Me&&(K=Pt(K)),F(K,a.ADD_ATTR,re))),de(a,"ADD_FORBID_CONTENTS")&&_t(a.ADD_FORBID_CONTENTS)&&(et===mi&&(et=Pt(et)),F(et,a.ADD_FORBID_CONTENTS,re)),kn&&(V["#text"]=!0),Qe&&F(V,["html","head","body"]),V.table&&(V.tbody=!0,delete Ve.tbody),a.TRUSTED_TYPES_POLICY){if(typeof a.TRUSTED_TYPES_POLICY.createHTML!="function")throw Oe('TRUSTED_TYPES_POLICY configuration option must provide a "createHTML" hook.');if(typeof a.TRUSTED_TYPES_POLICY.createScriptURL!="function")throw Oe('TRUSTED_TYPES_POLICY configuration option must provide a "createScriptURL" hook.');const h=$;$=a.TRUSTED_TYPES_POLICY;try{oe=H("")}catch(x){throw $=h,x}}else a.TRUSTED_TYPES_POLICY===null?($=void 0,oe=""):($===void 0&&($=ye()),$&&typeof oe=="string"&&(oe=H("")));At=le(a)},yi=F({},[...zn,...$n,...Wa]),vi=F({},[...Bn,...Ga]),Xr=function(a,u,h){return u===Ae?a==="svg":u===Xt?a==="svg"&&(h==="annotation-xml"||vn[h]):!!yi[a]},Kr=function(a,u,h){return u===Ae?a==="math":u===Kt?a==="math"&&Tn[h]:!!vi[a]},Qr=function(a,u,h){return u===Kt&&!Tn[h]||u===Xt&&!vn[h]?!1:!vi[a]&&(Gr[a]||!yi[a])},Jr=function(a){const u=Y(a),h=Fe(M(a)),x=b(a);let E=ht,N="template";return x&&P(x)===J.element&&(E=Y(x),N=Fe(M(x))),ki[u]?u===Kt?Xr(h,E,N):u===Xt?Kr(h,E,N):u===Ae?Qr(h,E,N):ft==="application/xhtml+xml":!1},He=function(a){Nt(e.removed,{element:a}),Ei(a);try{b(a).removeChild(a)}catch{if(m(a),!b(a))throw Oe("a node selected for removal could not be detached from its tree and cannot be safely returned; refusing to sanitize in place")}},Ti=function(a,u,h){try{T(a,u)}catch{try{a.removeAttribute(h)}catch{}}},ea=function(a){Et(a);const u=_(a);u&&fe(Fi(u),h=>{try{k(a,h)}catch{}}),P(a)===J.element&&Sn(a,!1)},mt=function(a,u,h){if(!h)try{h=u.getAttributeNode(a)}catch{h=null}if(Nt(e.removed,{attribute:h||null,from:u}),h)Ti(u,h,a);else try{u.removeAttribute(a)}catch{}if(a==="is")if(pt||Vt)try{He(u)}catch{}else try{u.setAttribute(a,"")}catch{}},Sn=function(a,u){const h=j(a);if(h)for(let x=h.length-1;x>=0;--x){const E=h[x],N=E&&E.name;typeof N=="string"&&!(u&&K[re(N)])&&Ti(a,E,N)}},An=function(a,u){let h=arguments.length>2&&arguments[2]!==void 0?arguments[2]:!1;const x=[a];for(;x.length>0;){const E=x.pop();if(u(E)===!1)continue;if(h&&P(E)===J.element){const I=w(E);gt(I)&&x.push(I)}const N=_(E);if(N)for(let I=N.length-1;I>=0;--I)x.push(N[I])}},Et=function(a){An(a,u=>{P(u)===J.element&&Sn(u,!0)})},En=function(a){const u=[];return An(a,h=>{u.push(h)},!0),u},ta=function(a){let u=null;return f&&fe(a,h=>{P(h)===J.element&&re(M(h))==="selectedcontent"&&(u=u||new f(()=>{}),u.observe(h,{childList:!0}))}),u},na=function(a){fe(a.takeRecords(),u=>{fe(u.addedNodes,Et),fe(u.removedNodes,Et)}),a.disconnect()},ia=function(a,u){const h=In();fe(En(a),x=>{P(x)===J.element&&Dn(h,x)}),fe(u,x=>{P(x)===J.element&&!Lt(h,x)&&Sn(x,!0)})},Si=function(a,u){let h=!1;return fe(e.removed,x=>{x.element&&(h=h||x.element===a,Et(x.element))}),ia(a,u),h},Rn=function(a,u){ea(a),Si(a,u)},Ai=8,ra=function(a,u){const h=Pe;let x=null;const E=()=>(x||(x=In(),fe(u,N=>{Dn(x,N)})),x);for(let N=0;;N++){const I=En(a),Q=[a];let ze=!1;if(fe(I,Ne=>{P(Ne)===J.documentFragment?Nt(Q,Ne):!ze&&!Lt(h,Ne)&&(ze=Lt(E(),Ne))}),!ze)return;if(N>=Ai)throw Oe("the tree kept changing during in-place sanitization; refusing to return it");fe(Q,(Ne,Le)=>{aa(Ne,Le>0,a,E())})}},aa=function(a,u,h,x){const E=en(a);let N;for(;N=E.nextNode();)!Lt(x,N)||Lt(Pe,N)||(u&&Ce(te.uponSanitizeShadowNode,N,null),Nn(N,h))},sa=function(a){if(!Pe)return;Dn(Pe,a);const u=qi(Je,a);if(u!==void 0){if(u>=Ai)throw Oe("the tree kept changing during in-place sanitization; refusing to return it");Hi(Je,a,u+1)}},Ei=function(a){Pe&&(Ia(Pe,a),qi(Je,a)===void 0&&Hi(Je,a,0))},Ri=function(a,u){return Ke?a==="patchsrc"?!0:a==="for"&&u!=="label"&&u!=="output":!1},oa=function(a){Ke&&An(a,u=>{const h=P(u);if(h===J.processingInstruction||h===J.comment&&se(is,u.data)){try{m(u)}catch{}return!1}if(h===J.element){const x=u,E=re(M(u));try{x.hasAttribute&&x.hasAttribute("patchsrc")&&x.removeAttribute("patchsrc"),x.hasAttribute&&x.hasAttribute("for")&&Ri("for",E)&&x.removeAttribute("for")}catch{}}return!0})},ji=function(a){let u=null,h=null;if(bn)a="<remove></remove>"+a;else{const N=Ma(a,os);h=N&&N[0]}ft==="application/xhtml+xml"&&ht===Ae&&(a='<html xmlns="http://www.w3.org/1999/xhtml"><head></head><body>'+a+"</body></html>");const x=$?H(a):a;if(ht===Ae)try{u=new g().parseFromString(x,ft)}catch{}if(!u||!u.documentElement){u=ie.createDocument(ht,"template",null);try{u.documentElement.innerHTML=yn?oe:x}catch{}}const E=u.body||u.documentElement;return a&&h&&E.insertBefore(n.createTextNode(h),E.childNodes[0]||null),ht===Ae?qe.call(u,Qe?"html":"body")[0]:Qe?u.documentElement:E},en=function(a){let u=arguments.length>1&&arguments[1]!==void 0?arguments[1]:!1;const h=X?X(a):a.ownerDocument;return ce.call(h||a,a,(u?0:p.SHOW_ELEMENT)|p.SHOW_COMMENT|p.SHOW_TEXT|p.SHOW_PROCESSING_INSTRUCTION|p.SHOW_CDATA_SECTION,null)},tn=function(a){return a=Ot(a,gn," "),a=Ot(a,xn," "),a=Ot(a,Ut," "),a},jn=function(a){var u;Cn(a);const h=(u=a.querySelectorAll)===null||u===void 0?void 0:u.call(a,"template");h&&fe(h,x=>{gt(x.content)&&jn(x.content)})},la="table,tbody,thead,tfoot,tr,colgroup",ca=F({},["caption","colgroup","col","thead","tbody","tfoot","tr","td","th","style","script","template"]),ua=function(a){var u;if(ft==="application/xhtml+xml")return;const h=(u=a.querySelectorAll)===null||u===void 0?void 0:u.call(a,la);!h||h.length===0||fe(h,x=>{fe(Fi(_(x)),E=>{const N=P(E);if(!(N===J.text?se(Xa,E.data):N===J.element&&!ca[Fe(M(E))]))return;let I=x;for(;I&&Fe(M(I))!=="table";)I=I===a?null:b(I);const Q=I&&I!==a?b(I):null;if(Q)try{Q.insertBefore(E,I)}catch{}})})},Cn=function(a){ua(a),a.normalize();const u=en(a,!0);let h=null,x=u.nextNode();for(;x;){let E=x.data;if(se(Qi,E)&&(E=Ot(E,Qi,""),x.data=E),se(Ki,E)&&(E=tn(E),x.data=E),E&&P(x)===J.text){if(h){const N=h.data,I=N[N.length-1]+E[0];se(Ki,I)&&(h.data=tn(N+E[0]))}h=x}x=u.nextNode()}},nn=function(a){const u=D?D(a):null;return typeof u!="string"||re(u)!=="form"?!1:typeof a.nodeName!="string"||typeof a.textContent!="string"||typeof a.removeChild!="function"||a.attributes!==j(a)||typeof a.removeAttribute!="function"||typeof a.removeAttributeNode!="function"||typeof a.getAttributeNode!="function"||typeof a.setAttribute!="function"||typeof a.namespaceURI!="string"||typeof a.insertBefore!="function"||typeof a.hasChildNodes!="function"||a.nodeType!==L(a)||a.childNodes!==_(a)},Ci=function(a){if(!L||typeof a!="object"||a===null)return null;try{const u=L(a);return typeof u=="number"?u:null}catch{return null}},gt=function(a){return Ci(a)===J.documentFragment},Rt=function(a){return Ci(a)!==null};function Ce(y,a,u){y.length!==0&&fe(y,h=>{h.call(e,a,u,At)})}const pa=function(a,u){const h=!!us[u],x=!!ls[u];return!h&&!x&&!cs[u]||Y(a)!==Ae?!1:h?a.hasChildNodes():Rt(a.firstElementChild)?!0:x&&typeof a.textContent=="string"&&se(Fn,a.textContent)},da=function(a,u,h,x){return!!(Ke&&h===J.element&&!(u==="body"&&b(a)===x)&&a.hasChildNodes()&&!Rt(a.firstElementChild)&&se(Fn,a.textContent)&&se(Fn,a.innerHTML)||Ke&&h===J.element&&pa(a,u)||h===J.processingInstruction||Ke&&h===J.comment&&se(rs,a.data))},rn=function(a,u){if(a instanceof RegExp)return se(a,u);if(a instanceof Function){for(var h=arguments.length,x=new Array(h>2?h-2:0),E=2;E<h;E++)x[E-2]=arguments[E];return!!a(u,...x)}return!1},ha=function(a,u,h){if(!Ve[u]&&Oi(u)&&rn(Te.tagNameCheck,u))return!1;if(kn&&!et[u]&&!et[Fe(u)]){const x=b(a),E=_(a);if(E&&x&&a!==h){const N=E.length;for(let I=N-1;I>=0;--I)x.insertBefore(E[I],v(a))}}return He(a),!0},Ni=function(a,u,h,x){return a.length===0?u:u===h||u===x?Pt(u):u},jt=function(a,u){return a===u||b(a)!==null?!1:(wn&&Et(a),Ei(a),!0)},fa=function(a,u){if(sa(a),Ce(te.beforeSanitizeElements,a,null),jt(a,u))return!0;if(nn(a))return He(a),!0;const h=re(M(a)),x=P(a);if(V=Ni(te.uponSanitizeElement,V,Tt,Zt),Ce(te.uponSanitizeElement,a,{tagName:h,allowedTags:V}),jt(a,u))return!0;if(da(a,h,x,u))return He(a),!0;if((Ve[h]||!(Z.tagCheck instanceof Function&&Z.tagCheck(h))&&!V[h])&&ha(a,h,u))return!0;if(x===J.element&&!Jr(a)||(h==="noscript"||h==="noembed"||h==="noframes")&&se(as,a.innerHTML))return He(a),!0;if(ke&&x===J.text){const E=a.textContent,N=tn(E);E!==N&&(Nt(e.removed,{element:a.cloneNode()}),a.textContent=N)}return Ce(te.afterSanitizeElements,a,null),jt(a,u)},Li=function(a,u,h){if(R[u]||Ri(u,a)||di&&(u==="id"||u==="name")&&(h in n||h in Vr))return!1;const x=K[u]||Z.attributeCheck instanceof Function&&Z.attributeCheck(u,a);if(Xe&&se(Ft,u)||ct&&se(qt,u))return!0;if(!x)return Oi(a)&&rn(Te.tagNameCheck,a)&&rn(Te.attributeNameCheck,u,a)||u==="is"&&Te.allowCustomizedBuiltInElements&&rn(Te.tagNameCheck,h);if(bi[u])return!0;const E=Ot(h,Ht,"");return se(Wt,E)||(u==="src"||u==="xlink:href"||u==="href")&&a!=="script"&&Pn(h,"data:")===0&&gi[a]||St&&!se(vt,E)?!0:!h},ma=F({},["annotation-xml","color-profile","font-face","font-face-format","font-face-name","font-face-src","font-face-uri","missing-glyph"]),Oi=function(a){return!ma[Fe(a)]&&se(De,a)},ga=function(a,u,h,x){if($&&typeof d=="object"&&typeof d.getAttributeType=="function"&&!h)switch(d.getAttributeType(a,u)){case"TrustedHTML":return H(x);case"TrustedScriptURL":return we(x)}return x},xa=function(a,u,h,x){try{return h?a.setAttributeNS(h,u,x):a.setAttribute(u,x),nn(a)?(He(a),!1):!0}catch{return mt(u,a),!1}},Ii=function(a,u){return Ke&&se(ss,u)?!0:Fe(a)==="attributename"&&Pn(u,"href")!==-1},ba=function(a,u){if(Ce(te.beforeSanitizeAttributes,a,null),jt(a,u))return;const h=ae(a);if(!h||nn(a))return;K=Ni(te.uponSanitizeAttribute,K,Me,Yt);const x={attrName:"",attrValue:"",keepAttr:!0,allowedAttributes:K,forceKeepAttr:void 0};let E=h.length;const N=re(M(a));for(;E--;){const I=h[E];if(!I)continue;const Q=I.name,ze=I.namespaceURI,Ne=I.value,Le=re(Q),tt=Ne;let ue=Q==="value"?tt:Pa(tt),pe=!1;if(x.attrName=Le,x.attrValue=ue,x.keepAttr=!0,x.forceKeepAttr=void 0,Ce(te.uponSanitizeAttribute,a,x),ue=x.attrValue,hi&&(Le==="id"||Le==="name")&&Pn(ue,fi)!==0&&(mt(Q,a,I),ue=fi+ue,pe=!0),Ii(Q,ue)){mt(Q,a,I);continue}if(!x.forceKeepAttr){if(!x.keepAttr){mt(Q,a,I);continue}if(!ut&&se(er,ue)){mt(Q,a,I);continue}if(ke&&(ue=tn(ue)),!Li(N,Le,ue)){mt(Q,a,I);continue}ue=ga(N,Le,ze,ue),ue!==tt&&xa(a,Q,ze,ue)&&pe&&Ui(e.removed)}}Ce(te.afterSanitizeAttributes,a,null),jt(a,u)},Nn=function(a,u){fa(a,u),ba(a,u),gt(a.content)&&Ln(a.content)},Ln=function(a){let u=null;const h=en(a);for(Ce(te.beforeSanitizeShadowDOM,a,null);u=h.nextNode();)if(Ce(te.uponSanitizeShadowNode,u,null),Nn(u,a),P(u)===J.element){const x=w(u);gt(x)&&(On(x),Ln(x))}ke&&Cn(a),Ce(te.afterSanitizeShadowDOM,a,null)},On=function(a){const u=[{node:a,shadow:null}];for(;u.length>0;){const h=u.pop();if(h.shadow){Ln(h.shadow);continue}const x=h.node,E=P(x)===J.element,N=_(x);if(N)for(let I=N.length-1;I>=0;--I)u.push({node:N[I],shadow:null});if(E){const I=D?D(x):null;if(typeof I=="string"&&re(I)==="template"){const Q=x.content;gt(Q)&&u.push({node:Q,shadow:null})}}if(E){const I=w(x);gt(I)&&u.push({node:null,shadow:I},{node:I,shadow:null})}}},_a=function(a){let u=arguments.length>1&&arguments[1]!==void 0?arguments[1]:{},h=null,x=null,E=null,N=null;if(yn=!a,yn&&(a="<!-->"),typeof a!="string"&&!Rt(a)&&(a=Fa(a),typeof a!="string"))throw Oe("dirty is not a string, aborting");if(!e.isSupported)return a;Gt?(V=Zt,K=Yt):Jt(u),Qt=At,e.removed=[];const I=wn&&typeof a!="string"&&Rt(a);let Q=[];const ze=Pe,Ne=Je;if(I){oa(a),Q=En(a);const pe=M(a);if(typeof pe=="string"){const Ct=re(pe);if(!V[Ct]||Ve[Ct])throw Rn(a,Q),Oe("root node is forbidden and cannot be sanitized in-place")}if(nn(a))throw Rn(a,Q),Oe("root node is clobbered and cannot be sanitized in-place");Pe=In(),Je=Da()}else if(Rt(a)){h=ji("<!---->");const pe=h.ownerDocument;x=pe.importNode(a,!0);const Ct=x.nodeType===J.element&&Y(x)===Ae;Ct&&pe.body&&x.nodeName==="BODY"?(pe.documentElement.replaceChild(x,pe.body),h=x):Ct&&x.nodeName==="HTML"?(pe.replaceChild(x,pe.documentElement),h=x):h.appendChild(x),On(h)}else{if(!pt&&!ke&&!Qe&&a.indexOf("<")===-1)return _e(a);if(h=ji(a),!h)return pt?null:_n?oe:""}h&&bn&&He(h.firstChild);const Le=I?a:h;let tt=null;try{I&&(tt=ta(Q),On(a));const pe=en(Le);for(;E=pe.nextNode();)Nn(E,Le);I&&ra(a,Q)}catch(pe){throw I&&Rn(a,Q),pe}finally{tt&&na(tt),Pe=ze,Je=Ne}if(I){if(Si(a,Q))throw Oe("a node selected for removal could not be safely returned; refusing to sanitize in place");return ke&&jn(a),a}if(pt){if(ke&&jn(h),Vt)for(N=ve.call(h.ownerDocument);h.firstChild;)N.appendChild(h.firstChild);else N=h;return(K.shadowroot||K.shadowrootmode)&&(N=mn.call(i,N,!0)),N}ke&&Cn(h);let ue=Qe?h.outerHTML:h.innerHTML;return Qe&&V["!doctype"]&&h.ownerDocument&&h.ownerDocument.doctype&&h.ownerDocument.doctype.name&&se(ts,h.ownerDocument.doctype.name)&&(ue="<!DOCTYPE "+h.ownerDocument.doctype.name+`>
`+ue),_e(ue)};return e.sanitize=function(y){let a=arguments.length>1&&arguments[1]!==void 0?arguments[1]:{};const u=Qt,h=V,x=K,E=e.removed;Qt=null;try{return _a(y,a)}finally{Qt=u,u&&(Gt||Jt(u),V=h,K=x,e.removed=E)}},e.setConfig=function(){let y=arguments.length>0&&arguments[0]!==void 0?arguments[0]:{};Jt(y),Gt=!0,Zt=V,Yt=K},e.clearConfig=function(){At=null,Gt=!1,Zt=null,Yt=null,$=he,oe=""},e.isValidAttribute=function(y,a,u){At||Jt({});const h=re(y),x=re(a);return typeof u=="string"&&(Ii(a,u)||!ut&&se(er,u))?!1:Li(h,x,u)},e.addHook=function(y,a){typeof a=="function"&&de(te,y)&&Nt(te[y],a)},e.removeHook=function(y,a){if(de(te,y)){if(a!==void 0){const u=La(te[y],a);return u===-1?void 0:Oa(te[y],u,1)[0]}return Ui(te[y])}},e.removeHooks=function(y){de(te,y)&&(te[y]=[])},e.removeAllHooks=function(){te=tr()},e}var hs=vr();function ti(){return{async:!1,breaks:!1,extensions:null,gfm:!0,hooks:null,pedantic:!1,renderer:null,silent:!1,tokenizer:null,walkTokens:null}}var lt=ti();function Tr(t){lt=t}var rt={exec:()=>null};function nt(t){let e=[];return n=>{let i=Math.max(0,Math.min(3,n-1)),r=e[i];return r||(r=t(i),e[i]=r),r}}function O(t,e=""){let n=typeof t=="string"?t:t.source,i={replace:(r,s)=>{let o=typeof s=="string"?s:s.source;return o=o.replace(q.caret,"$1"),n=n.replace(r,o),i},getRegex:()=>new RegExp(n,e)};return i}var Yn=((t="")=>{try{return!!new RegExp("(?<=1)(?<!1)"+t)}catch{return!1}})(),Sr="^ *([^\\n ].*)\\n {0,3}((?:\\| *)?:?-+:? *(?:\\| *:?-+:? *)*(?:\\| *)?)",q={codeRemoveIndent:/^(?: {0,3}\t| {1,4})/gm,listInterruptsParagraph:/^ {0,3}(?:[*+-]|0{0,8}1[.)])[ \t]+[^ \t\n]/,outputLinkReplace:/\\([\[\]])/g,indentCodeCompensation:/^( {1,3})(?:`{3}|~{3})/,beginningSpace:/^[ \t]{1,3}/,endingHash:/#$/,startingSpaceChar:/^ /,endingSpaceChar:/ $/,endingSpaceTabChar:/[ \t]$/,nonSpaceChar:/[^ ]/,newLineCharGlobal:/\n/g,tabCharGlobal:/\t/g,leadingSpaceTab:/^[ \t]+/,multipleSpaceGlobal:/\s+/g,multipleSpaceTabGlobal:/[ \t\r\n]+/g,blankLine:/^[ \t]*$/,doubleBlankLine:/\n[ \t]*\n[ \t]*$/,textIndentedContinuation:/^(?:\n(?: {4}| {0,3}\t)[ \t]*[^ \t\n][^\n]*)+/,blockquoteStart:/^ {0,3}>/,blockquoteSetextReplace:/\n {0,3}((?:=+|-+)[ \t]*)(?=\n|$)/g,blockquoteSetextReplace2:/^ {0,3}>[ \t]?/gm,blockquoteMarkerWhitespace:/^( {0,3}>)(\t[ \t]*)/gm,blockquoteFenceOpen:/^ {0,3}(`{3,}(?=[^`]*$)|~{3,})/,blockquoteFenceClose:/^ {0,3}(`{3,}|~{3,})[ \t]*$/,blockquoteListItemStart:/^ {0,3}(?:[*+-]|\d{1,9}[.)])(?:[ \t]|$)/,nestedBlockMarker:/^ {0,3}(?:(?:[*+-]|\d{1,9}[.)])(?: |$)|> ?)/,listSetextUnderline:/^ {0,3}(?:=+|-+)[ \t]*$/,listReplaceNesting:/^ {1,4}(?=( {4})*[^ ])/g,listIsTask:/^\[[ xX]\][ \t]+\S/,listReplaceTask:/^\[[ xX]\][ \t]+/,listTaskCheckbox:/\[[ xX]\]/,anyLine:/\n.*\n/,hrefBrackets:/^<(.*)>$/,tableHeader:new RegExp(Sr+"(?:\\n|$)"),tableDelimiter:/[:|]/,tableContent:/[^ \t\r\n]/,tableAlignChars:/^\||\| *$/g,tableRowBlankLine:/\n[ \t]*$/,tableAlignRight:/^ *-+: *$/,tableAlignCenter:/^ *:-+: *$/,tableAlignLeft:/^ *:-+ *$/,startATag:/^<a /i,endATag:/^<\/a>/i,startPreScriptTag:/^<(pre|code|kbd|script)(\s|>)/i,endPreScriptTag:/^<\/(pre|code|kbd|script)(\s|>)/i,startAngleBracket:/^</,endAngleBracket:/>$/,pedanticHrefTitle:/^([^'"]*[^\s])\s+(['"])(.*)\2/,unicodeAlphaNumeric:/[\p{L}\p{N}]/u,numericCharacterReference:/&#(?:(\d{1,7})|[Xx]([A-Fa-f0-9]{1,6}));/,numericCharacterReferenceOrAmpersand:/&#(?:(\d{1,7})|[Xx]([A-Fa-f0-9]{1,6}));|&(?!(#\d{1,7}|#[Xx][a-fA-F0-9]{1,6}|\w+);)/g,escapeTest:/[&<>"']/,escapeReplace:/[&<>"']/g,escapeTestNoEncode:/[<>"']|&(?!(#\d{1,7}|#[Xx][a-fA-F0-9]{1,6}|\w+);)/,escapeReplaceNoEncode:/[<>"']|&(?!(#\d{1,7}|#[Xx][a-fA-F0-9]{1,6}|\w+);)/g,caret:/(^|[^\[])\^/g,percentDecode:/%25/g,findPipe:/\|/g,splitPipe:/ \|/,slashPipe:/\\\|/g,carriageReturn:/\r\n|\r/g,spaceLine:/^ +$/gm,notSpaceStart:/^\S*/,endingNewline:/\n$/,listItemRegex:t=>new RegExp(`^( {0,3}${t})((?:[	 ][^\\n]*)?(?:\\n|$))`),nextBulletRegex:nt(t=>new RegExp(`^ {0,${t}}(?:[*+-]|\\d{1,9}[.)])((?:[ 	][^\\n]*)?(?:\\n|$))`)),hrRegex:nt(t=>new RegExp(`^ {0,${t}}((?:-[ 	]*){3,}|(?:_[ 	]*){3,}|(?:\\*[ 	]*){3,})(?:\\n+|$)`)),fencesBeginRegex:nt(t=>new RegExp(`^ {0,${t}}(?:\`{3,}(?=[^\`\\n]*(?:\\n|$))|~~~)`)),headingBeginRegex:nt(t=>new RegExp(`^ {0,${t}}#{1,6}(?:[ \\t\\n]|$)`)),pedanticHeadingBeginRegex:nt(t=>new RegExp(`^ {0,${t}}#`)),htmlBeginRegex:nt(t=>new RegExp(`^ {0,${t}}(?:</?(?:${ii})(?:[ \\t]+|\\n|$|/?>)|<(?:(?:script|pre|style|textarea)(?:[\\s>]|$)|!--)|<\\?|<![A-Za-z]|<!\\[CDATA\\[)`,"i")),blockquoteBeginRegex:nt(t=>new RegExp(`^ {0,${t}}>`)),nestedContainerMarkers:/^(?: {0,3}(?:(?:[*+-]|\d{1,9}[.)])[ \t]+|>[ \t]?))+/,listTextInterrupt:/^(?:[><]|#{1,6}(?:[ \t]|$)|```|~~~|(?:[*+-]|\d{1,9}[.)])(?:[ \t]|$)|(?:=+|-+)[ \t]*$|(?:[-*_][ \t]*){3,}$)|\|/},fs=/^(?:[ \t]*(?:\n|$))+/,ms=/^((?: {4}| {0,3}\t)[^\n]+(?:\n(?:[ \t]*(?:\n|$))*)?)+/,gs=/^ {0,3}(`{3,}(?=[^`\n]*(?:\n|$))|~{3,})([^\n]*)(?:\n|$)(?:|([\s\S]*?)(?:\n|$))(?: {0,3}(?:(?=`)\1`*|(?=~)\1~*)[ \t]*(?=\n|$)|$)/,zt=/^ {0,3}((?:-[\t ]*){3,}|(?:_[ \t]*){3,}|(?:\*[ \t]*){3,})(?:\n+|$)/,xs=/^ {0,3}(#{1,6})(?=[ \t\n]|$)(.*)(?:\n+|$)/,$t=/ {0,3}#{1,6}(?:[ \t\n]|$)/,ni=/ {0,3}(?:[*+-]|\d{1,9}[.)])/,ii="address|article|aside|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|meta|nav|noframes|ol|optgroup|option|p|param|search|section|summary|table|tbody|td|tfoot|th|thead|title|tr|track|ul",Bt=O(" {0,3}(?:</?(?:tag)(?:[ \\t]+|\\n|/?>)|<(?:(?:script|pre|style|textarea)(?:[\\s>]|$)|!--)|<\\?|<![A-Za-z]|<!\\[CDATA\\[)").replace("tag",ii).getRegex(),Ar=/^(?!bull |blockCode|fences|blockquote|heading|html|table)((?:.|\n(?![ \t]*\n|bull |fences|blockquote|heading|hr|html|table))+?)\n {0,3}(=+|-+)[ \t]*(?:\n+|$)/,Er=t=>O(Ar).replace(/bull/g,ni).replace(/blockCode/g,/(?: {4}| {0,3}\t)/).replace(/fences/g,/ {0,3}(?:`{3,}(?=[^`\n]*(?:\n|$))|~{3,})/).replace(/blockquote/g,/ {0,3}>/).replace(/heading/g,t).replace(/hr/g,/ {0,3}(?:(?:-[\t ]*){3,}|(?:_[ \t]*){3,}|(?:\*[ \t]*){3,})(?:\n+|$)/).replace(/\|table/g,"").replace(/html/g,Bt).getRegex(),nr=Er($t),ir=O(Ar).replace(/bull/g,ni).replace(/blockCode/g,/(?: {4}| {0,3}\t)/).replace(/fences/g,/ {0,3}(?:`{3,}(?=[^`\n]*(?:\n|$))|~{3,})/).replace(/blockquote/g,/ {0,3}>/).replace(/heading/g,$t).replace(/hr/g,/ {0,3}(?:(?:-[\t ]*){3,}|(?:_[ \t]*){3,}|(?:\*[ \t]*){3,})(?:\n+|$)/).replace(/table/g,/ {0,3}\|?(?:[:\- ]*\|)+[\:\- ]*\n/).replace(/html/g,Bt).getRegex(),ri=/^([^\n]+(?:\n(?!hr|heading|lheading|blockquote|fences|list|html|table|[ \t]+\n)[^\n]+)*)/,bs=/^[^\n]+/,ai=/(?!\s*\])(?:\\[\s\S]|[^\[\]\\\n]|\n(?![ \t]*\n))+/,_s=O(/^ {0,3}\[(label)\]: *(?:\n[ \t]*)?([^<\s][^\s]*|<(?:\\.|[^\n<>\\])*>)(?:(?: +(?:\n[ \t]*)?| *\n[ \t]*)(title))? *(?:\n+|$)/).replace("label",ai).replace("title",/(?:"(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\\n]|\n(?!\n))*'|\((?:\\[\s\S]|[^()\\])*\))/).getRegex(),ks=O(/^(bull)([ \t][^\n]*?)?(?:\n|$)/).replace(/bull/g,ni).getRegex(),si=/<!--(?:-?>|[\s\S]*?(?:-->|$))/,ws=O("^ {0,3}(?:<(script|pre|style|textarea)(?:[\\s>]|$)[\\s\\S]*?(?:</\\1>[^\\n]*\\n*|$)|comment[^\\n]*(\\n+|$)|<\\?[\\s\\S]*?(?:\\?>[^\\n]*\\n*|$)|<![A-Z][\\s\\S]*?(?:>[^\\n]*\\n*|$)|<!\\[CDATA\\[[\\s\\S]*?(?:\\]\\]>[^\\n]*\\n*|$)|</?(tag)(?:[ \\t]+|\\n|/?>|$)[\\s\\S]*?(?:(?:\\n[ 	]*)+\\n|$)|<(?!(?:script|pre|style|textarea)(?![a-z0-9-]))([a-z][a-z0-9-]*)(?:attribute)*?[ \\t]*/?>(?=[ \\t]*(?:\\n|$))[\\s\\S]*?(?:(?:\\n[ 	]*)+\\n|$)|</[a-z][a-z0-9-]*\\s*>(?=[ \\t]*(?:\\n|$))[\\s\\S]*?(?:(?:\\n[ 	]*)+\\n|$))","i").replace("comment",si).replace("tag",ii).replace("attribute",/[ \t]+[a-zA-Z:_][\w.:-]*(?:[ \t]*=[ \t]*"[^"\n]*"|[ \t]*=[ \t]*'[^'\n]*'|[ \t]*=[ \t]*[^\s"'=<>`]+)?/).getRegex(),oi=(t,e=$t)=>O(ri).replace("hr",zt).replace("heading",e).replace("|lheading","").replace("|table","").replace("blockquote"," {0,3}>").replace("fences"," {0,3}(?:`{3,}(?=[^`\\n]*(?:\\n|$))|~~~)[^\\n]*(?:\\n|$)").replace("list",t).replace("html",Bt).getRegex(),ys=oi(q.listInterruptsParagraph),Rr=/ {0,3}(?:[*+-]|\d{1,9}[.)])(?:[ \t]|\n|$)/,vs=oi(Rr),rr=/ {0,3}> ?(?:(?!blank)(paragraph)|[^\n]*)(?:\n|$)/,jr=t=>O(/^(first)(?:next)*/).replace("first",O(rr).replace("blank",/[ \t]*(?:\n|$)| {4}/).getRegex()).replace("next",O(rr).replace("blank",/[ \t]*(?:\n|$)/).getRegex()).replace(/paragraph/g,t).getRegex(),Ts=jr(vs),li={blockquote:Ts,code:ms,def:_s,fences:gs,heading:xs,hr:zt,html:ws,lheading:nr,lheadingAfterDef:O(nr).replace("(?: {4}| {0,3}\\t)|","").getRegex(),list:ks,newline:fs,paragraph:ys,table:rt,text:bs},Ss=O(Sr+"(?:\\n((?:(?! *\\n|hr|heading|blockquote|code|fences|list|html).*(?:\\n|$))*)\\n*|$)").replace("hr",zt).replace("heading",$t).replace("blockquote"," {0,3}>").replace("code","(?: {4}| {0,3}	)[^\\n]").replace("fences"," {0,3}(?:`{3,}(?=[^`\\n]*(?:\\n|$))|~~~)[^\\n]*(?:\\n|$)").replace("list"," {0,3}(?:[*+-]|0{0,8}1[.)])[ \\t]").replace("html",Bt).getRegex(),As={...li,lheading:ir,lheadingAfterDef:O(ir).replace("(?: {4}| {0,3}\\t)|","").getRegex(),table:Ss,paragraph:O(ri).replace("hr",zt).replace("heading",$t).replace("|lheading","").replace("table",q.tableHeader).replace("blockquote"," {0,3}>").replace("fences"," {0,3}(?:`{3,}(?=[^`\\n]*(?:\\n|$))|~~~)[^\\n]*(?:\\n|$)").replace("list",q.listInterruptsParagraph).replace("html",Bt).getRegex()},Cr=/ {0,3}#{1,6}(?:\s|$)/,Es=Er(Cr),Rs={...li,blockquote:jr(oi(Rr,Cr)),html:O(`^ *(?:comment(?: *\\n|\\s*$)|<(tag)[\\s\\S]+?</\\1>(?: *\\n{2,}|\\s*$)|<tag(?:"[^"]*"|'[^']*'|\\s[^'"/>\\s]*)*?/?>(?: *\\n{2,}|\\s*$))`).replace("comment",si).replace(/tag/g,"(?!(?:a|em|strong|small|s|cite|q|dfn|abbr|data|time|code|var|samp|kbd|sub|sup|i|b|u|mark|ruby|rt|rp|bdi|bdo|span|br|wbr|ins|del|img)\\b)\\w+(?!:|[^\\w\\s@]*@)\\b").getRegex(),def:/^ *\[([^\]]+)\]: *<?([^\s>]+)>?(?: +(["(][^\n]+[")]))? *(?:\n+|$)/,heading:/^(#{1,6})(.*)(?:\n+|$)/,fences:rt,lheading:/^(.+?)\n {0,3}(=+|-+) *(?:\n+|$)/,paragraph:O(ri).replace("hr",zt).replace("heading",` *#{1,6} *[^
]`).replace("|table","").replace("blockquote"," {0,3}>").replace("|fences","").replace("|list","").replace("|html","").replace("|tag","").replace("lheading",Es).getRegex()},js=/^\\([!"#$%&'()*+,\-./:;<=>?@\[\]\\^_`{|}~])/,Cs=/^(`+)([^`]|[^`][\s\S]*?[^`])\1(?!`)/,Nr=/^( {2,}|\\)\n(?!\s*$)[ \t]*/,Ns=/^(`+|[^`])(?:(?= {2,}\n)|[\s\S]*?(?:(?=[\\<!\[`*_]|\b_|$)|[^ ](?= {2,}\n)))/,Ie=/[\p{P}\p{S}]/u,wt=/[\s\p{P}\p{S}]/u,yt=/[^\s\p{P}\p{S}]/u,Ls=O(/^((?![*_])punctSpace)/,"u").replace(/punctSpace/g,wt).getRegex(),Os=/[\p{Pi}\p{Ps}"']/u,Lr=/(?!~)[\p{P}\p{S}]/u,Is=/(?!~)[\s\p{P}\p{S}]/u,Ds=/(?:[^\s\p{P}\p{S}]|~)/u,Ms=O(/link|precode-code|html/,"g").replace("link",/\[(?:[^\[\]`]|(?<a>`+)[^`]+\k<a>(?!`))*?\]\((?:\\[\s\S]|[^\\\(\)]|\((?:\\[\s\S]|[^\\\(\)])*\))*\)/).replace("precode-",Yn?"(?<!`)()":"(^^|[^`])").replace("code",/(?<b>`+)[^`]+\k<b>(?!`)/).replace("html",/<(?! )[^<>]*?>/).getRegex(),Or=/^(?:\*+(?:((?!\*)punct)|([^\s*]))?)|^_+(?:((?!_)punct)|([^\s_]))?/,Ps=O(Or,"u").replace(/punct/g,Ie).getRegex(),zs=O(Or,"u").replace(/punct/g,Lr).getRegex(),$s=/^(?:\*+(?:((?!\*)(?!openQuote)punct)|([^\s*]))?)|^_+(?:((?!_)(?!openQuote)punct)|([^\s_]))?/,Bs=O($s,"u").replace(/openQuote/g,Os).replace(/punct/g,Ie).getRegex(),Ir="^[^_*]*?__[^_*]*?\\*[^_*]*?(?=__)|[^*]+(?=[^*])|(?!\\*)punct(\\*+)(?=[\\s]|$)|notPunctSpace(\\*+)(?!\\*)(?=punctSpace|$)|(?!\\*)punctSpace(\\*+)(?=notPunctSpace)|[\\s](\\*+)(?!\\*)(?=punct)|(?!\\*)punct(\\*+)(?!\\*)(?=punct)|notPunctSpace(\\*+)(?=notPunctSpace)",Us=O(Ir,"gu").replace(/notPunctSpace/g,yt).replace(/punctSpace/g,wt).replace(/punct/g,Ie).getRegex(),Fs=O(Ir,"gu").replace(/\(\?=\[\\s\]\|\$\)/g,"(?=~*(?:[\\s]|$))").replace(/\(\?=punctSpace\|\$\)/g,"(?=~*(?:punctSpace|$))").replace(/\(\?=notPunctSpace\)/g,`(?=~*${yt.source})`).replace(/\(\?=punct\)/g,"(?=~*punct)").replace(/notPunctSpace/g,Ds).replace(/punctSpace/g,Is).replace(/punct/g,Lr).getRegex(),qs="^[^_*]*?__[^_*]*?\\*[^_*]*?(?=__)|[^*]+(?=[^*])|(?!\\*)punct(\\*+)(?=[\\s]|$)|notPunctSpace(\\*+)(?!\\*)(?=punctSpace|$)|(?!\\*)[\\s](\\*+)(?=notPunctSpace)|[\\s](\\*+)(?!\\*)(?=punct)|(?!\\*)punct(\\*+)(?!\\*)(?=punct)|(?:(?!\\*)punct|notPunctSpace)(\\*+)(?!\\*)(?=notPunctSpace)",Hs=O(qs,"gu").replace(/notPunctSpace/g,yt).replace(/punctSpace/g,wt).replace(/punct/g,Ie).getRegex(),Ws=O("^[^_*]*?\\*\\*[^_*]*?_[^_*]*?(?=\\*\\*)|[^_]+(?=[^_])|(?!_)punct(_+)(?=[\\s]|$)|notPunctSpace(_+)(?!_)(?=punctSpace|$)|(?!_)punctSpace(_+)(?=notPunctSpace)|[\\s](_+)(?!_)(?=punct)|(?!_)punct(_+)(?!_)(?=punct)","gu").replace(/notPunctSpace/g,yt).replace(/punctSpace/g,wt).replace(/punct/g,Ie).getRegex(),Gs="^[^_*]*?\\*\\*[^_*]*?_[^_*]*?(?=\\*\\*)|[^_]+(?=[^_])|(?!_)punct(_+)(?=[\\s]|$)|notPunctSpace(_+)(?!_)(?=punctSpace|$)|(?!_)[\\s](_+)(?=notPunctSpace)|[\\s](_+)(?!_)(?=punct)|(?!_)punct(_+)(?!_)(?=punct)|(?:(?!_)punct|notPunctSpace)(_+)(?!_)(?=notPunctSpace)",Zs=O(Gs,"gu").replace(/notPunctSpace/g,yt).replace(/punctSpace/g,wt).replace(/punct/g,Ie).getRegex(),Ys=O(/^~~?(?:((?!~)punct)|[^\s~])/,"u").replace(/punct/g,Ie).getRegex(),Vs="^[^~]+(?=[^~])|(?!~)punct(~~?)(?=[\\s]|$)|notPunctSpace(~~?)(?!~)(?=punctSpace|$)|(?!~)punctSpace(~~?)(?=notPunctSpace)|[\\s](~~?)(?!~)(?=punct)|(?!~)punct(~~?)(?!~)(?=punct)|notPunctSpace(~~?)(?=notPunctSpace)",Xs=O(Vs,"gu").replace(/notPunctSpace/g,yt).replace(/punctSpace/g,wt).replace(/punct/g,Ie).getRegex(),Ks=O(/\\(punct)/,"gu").replace(/punct/g,Ie).getRegex(),Qs=O(/(`+)(?:[^`]|[^`][\s\S]*?[^`])\1(?!`)|`+|\\(punct)/,"gu").replace(/punct/g,Ie).getRegex(),Js=O(/^<(scheme:[^ \x00-\x1f<>]*|email)>/).replace("scheme",/[a-zA-Z][a-zA-Z0-9+.-]{1,31}/).replace("email",/[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+(@)[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+(?![-_])/).getRegex(),eo=O(si).replace("(?:-->|$)","-->").getRegex(),to=O("^comment|^</[a-zA-Z][a-zA-Z0-9-]*\\s*>|^<[a-zA-Z][a-zA-Z0-9-]*(?:attribute)*?\\s*/?>|^<\\?[\\s\\S]*?\\?>|^<![a-zA-Z]+\\s[\\s\\S]*?>|^<!\\[CDATA\\[[\\s\\S]*?\\]\\]>").replace("comment",eo).replace("attribute",/\s+[a-zA-Z:_][\w.:-]*(?:\s*=\s*"[^"]*"|\s*=\s*'[^']*'|\s*=\s*[^\s"'=<>`]+)?/).getRegex(),Dr=/\[(?:\\[\s\S]|[^\[\]\\])*\]/,pn=O(/(?:\[(?:brackets|\\[\s\S]|[^\[\]\\])*\]|\\[\s\S]|`+(?!`)[^`]*?`+(?!`)|``+(?=\])|[^\[\]\\`])*?/).replace("brackets",Dr).getRegex(),fn=/\\[^ \t\n\x00-\x1f]|\\(?=[ \t\n])|[^ \t\n\x00-\x1f\\()]/,no=O(/\((?:char)*\)/).replace("char",fn).getRegex(),io=O(/\((?:char|p1)*\)/).replace("char",fn).replace("p1",no).getRegex(),ro=O(/\((?:char|p2)*\)/).replace("char",fn).replace("p2",io).getRegex(),ao=O(/(?!<)(?:char|p3)+/).replace("char",fn).replace("p3",ro).getRegex(),so=O(/^!?\[(label)\]\([ \t\n]*(href)(?:(?:[ \t]+(?:\n[ \t]*)?|\n[ \t]*)(title))?[ \t\n]*\)/).replace("label",pn).replace("href",O(/<(?:\\.|[^\n<>\\])*>|bareHref|(?=\))/).replace("bareHref",ao).getRegex()).replace("title",/"(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\])*'|\((?:\\[\s\S]|[^()\\])*\)/).getRegex(),oo=O(/^!?\[(label)\]\[(ref)\]/).replace("label",pn).replace("ref",ai).getRegex(),lo=O(/^!?\[(ref)\](?:\[\])?/).replace("ref",ai).getRegex(),ar=/(?!\s*\])(?:\\[\s\S]|[^\[\]\\]){1,999}/,co=O(/(?:[^\[\]\\`]*(?:\[(?:brackets|\\[\s\S]|[^\[\]\\])*\]|\\[\s\S]|`+(?!`)[^`]*?`+(?!`)|``+(?=\]))){0,999}?[^\[\]\\`]*?/).replace("brackets",Dr).getRegex(),uo=O("reflink|nolink(?!\\()","g").replace("reflink",O(/^!?\[(label)\]\[(ref)\]/).replace("label",co).replace("ref",ar).getRegex()).replace("nolink",O(/^!?\[(ref)\](?:\[\])?/).replace("ref",ar).getRegex()).getRegex(),sr=/[hH][tT][tT][pP][sS]?|[fF][tT][pP]/,po=/[A-Za-z0-9._+-]+@[a-zA-Z0-9-_]+(?:\.[a-zA-Z0-9-_]*[a-zA-Z0-9])+(?![\w-])/,ho=O(/(?:mailto:email|xmpp:email(?:\/[A-Za-z0-9@.]+)?)/).replace(/email/g,po).getRegex(),ci={_backpedal:rt,anyPunctuation:Ks,anyPunctuationOutsideCode:Qs,autolink:Js,blockSkip:Ms,br:Nr,code:Cs,del:rt,delLDelim:rt,delRDelim:rt,emStrongLDelim:Ps,emStrongRDelimAst:Us,emStrongRDelimUnd:Ws,escape:js,link:so,nolink:lo,punctuation:Ls,reflink:oo,reflinkSearch:uo,tag:to,text:Ns,url:rt},fo={...ci,emStrongLDelim:Bs,emStrongRDelimAst:Hs,emStrongRDelimUnd:Zs,link:O(/^!?\[(label)\]\((.*?)\)/).replace("label",pn).getRegex(),reflink:O(/^!?\[(label)\]\s*\[([^\]]*)\]/).replace("label",pn).getRegex()},Vn={...ci,emStrongRDelimAst:Fs,emStrongLDelim:zs,delLDelim:Ys,delRDelim:Xs,url:O(/^emailProtocol|^((?:protocol):\/\/|www\.)(?:[a-zA-Z0-9\-]+\.?)+[^\s<]*|^email/).replace("emailProtocol",ho).replace("protocol",sr).replace("email",/[A-Za-z0-9._+-]+(@)[a-zA-Z0-9-_]+(?:\.[a-zA-Z0-9-_]*[a-zA-Z0-9])+(?![\w-])/).getRegex(),_backpedal:/(?:[^?!.,:;*_'"~()&]+|\([^)]*\)|&(?![a-zA-Z0-9]+;$)|[?!.,:;*_'"~)]+(?!$))+/,del:/^(~~?)(?=[^\s~])((?:\\[\s\S]|[^\\])*?(?:\\[\s\S]|[^\s~\\]))\1(?=[^~]|$)/,text:O(/^(?:[A-Za-z0-9.+-]+(?=@)|[^a-zA-Z0-9](?=emailProtocol)|(`+|~+|[^`~])(?:(?=[`~])|(?= {2,}\n)|(?=[a-zA-Z0-9.!#$%&'*+\/=?_`{\|}~-]+@)|[\s\S]*?(?:(?=[\\<!\[`*~_]|\b_|protocolStart(?:protocol):\/\/|wwwStart|$)|[^ ](?= {2,}\n)|[^a-zA-Z0-9](?=emailProtocol)|[^a-zA-Z0-9.!#$%&'*+\/=?_`{\|}~-](?=[a-zA-Z0-9.!#$%&'*+\/=?_`{\|}~-]+@))))/).replace("protocolStart",Yn?"(?<![a-zA-Z])":"").replace("protocol",sr).replace(/emailProtocol/g,/(?:mailto|xmpp):/).replace("wwwStart",Yn?"(?<![^\\s*_~(])www\\.":"www\\.").getRegex()},mo={...Vn,br:O(Nr).replace("{2,}","*").getRegex(),text:O(Vn.text).replace("\\b_","\\b_| {2,}\\n").replace(/\{2,\}/g,"*").getRegex()},sn={normal:li,gfm:As,pedantic:Rs},Dt={normal:ci,gfm:Vn,breaks:mo,pedantic:fo},go={"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"},or=t=>go[t];function me(t,e){if(e){if(q.escapeTest.test(t))return t.replace(q.escapeReplace,or)}else if(q.escapeTestNoEncode.test(t))return t.replace(q.escapeReplaceNoEncode,or);return t}function xo(t){return q.numericCharacterReference.test(t)?t.replace(q.numericCharacterReferenceOrAmpersand,(e,n,i)=>{if(n===void 0&&i===void 0)return"&amp;";let r=n===void 0?Number.parseInt(i,16):Number.parseInt(n,10);return r===0||r>1114111||r>=55296&&r<=57343?"�":r===38?"&amp;":String.fromCodePoint(r)}):t}function lr(t){try{t=encodeURI(t).replace(q.percentDecode,"%")}catch{return null}return t}function Hn(t,e){let n=t.replace(q.findPipe,(s,o,c)=>{let p=!1,g=o;for(;--g>=0&&c[g]==="\\";)p=!p;return p?"|":" |"}),i=n.split(q.splitPipe),r=0;if(q.tableContent.test(i[0])||i.shift(),i.length>0&&!q.tableContent.test(i[i.length-1])&&i.pop(),e)if(i.length>e)i.splice(e);else for(;i.length<e;)i.push("");for(;r<i.length;r++){let s=i[r],o=s.search(q.tableContent);if(o===-1){i[r]="";continue}let c=s.length;for(;!q.tableContent.test(s[c-1]);)c--;i[r]=s.slice(o,c).replace(q.slashPipe,"|")}return i}function $e(t,e,n){let i=t.length;if(i===0)return"";let r=0;for(;r<i&&t.charAt(i-r-1)===e;)r++;return t.slice(0,i-r)}function cr(t){let e=t.split(`
`),n=e.length-1;for(;n>=0&&q.blankLine.test(e[n]);)n--;return e.length-n<=2?t:e.slice(0,n+1).join(`
`)}function dn(t,e=!1){let n=e?q.multipleSpaceGlobal:q.multipleSpaceTabGlobal;return t.trim().replace(n," ").toLowerCase().toUpperCase().toLowerCase()}function ur(t,e){if(t.indexOf(e[0])===-1&&t.indexOf(e[1])===-1)return-1;let n=0;for(let i=0;i<t.length;i++)if(t[i]==="\\")i++;else if(t[i]===e[0])n++;else if(t[i]===e[1]&&(n--,n<0))return i;return n>0?-2:-1}var kt=new WeakMap;function ui(t){let e={"*":-1,_:-1},n=-1,i=t.length;for(let r=0;r<i;r++){let s=t[r];if(s!=="*"&&s!=="_"&&s!=="~")continue;let o=r===0?`
`:t[r-1],c=r+1;for(;c<i&&t[c]===s;)c++;o!==" "&&o!=="	"&&o!==`
`&&o!=="\r"&&o!=="\f"&&(s==="~"?n=r:e[s]=r),r=c-1}return{maskedSrc:t,lastPossibleEmStrongCloserIndex:e,lastPossibleDelCloserIndex:n}}function bo(t,e){let n=ui(e),i=kt.get(t);i?i.push(n):kt.set(t,[n])}function _o(t){let e=kt.get(t);e&&(e.pop(),e.length===0&&kt.delete(t))}function Mr(t,e,n){var r;let i=(r=kt.get(t))==null?void 0:r.at(-1);return i&&i.maskedSrc===e?i.lastPossibleEmStrongCloserIndex[n]:ui(e).lastPossibleEmStrongCloserIndex[n]}function Pr(t,e){var i;let n=(i=kt.get(t))==null?void 0:i.at(-1);return n&&n.maskedSrc===e?n.lastPossibleDelCloserIndex:ui(e).lastPossibleDelCloserIndex}function Mt(t,e=0){let n=e,i="";for(let r of t)if(r==="	"){let s=4-n%4;i+=" ".repeat(s),n+=s}else i+=r,n++;return i}function ko(t){let e,n=!1;return t.map(i=>{var g,f;if(n)return i;let{depth:r,expanded:s,keptIndent:o,content:c}=wo(i,(e==null?void 0:e.depth)??1/0);if((e==null?void 0:e.depth)!==r&&(e=void 0),e){let d=(g=q.blockquoteFenceClose.exec(c))==null?void 0:g[1];return!d||d[0]!==e.marker[0]||d.length<e.marker.length?o:(e=void 0,s)}if(n=q.blockquoteListItemStart.test(c),n)return i;let p=(f=q.blockquoteFenceOpen.exec(c))==null?void 0:f[1];return p&&(e={marker:p,depth:r}),s}).join(`
`)}function wo(t,e){let n=0,i=0,r=0,s=0,o="";for(;r<e;){let f=n,d=i;for(;t[f]===" "||t[f]==="	";)d+=pr(t[f],d),f++;if(t[f]!==">"||d-s>3)break;o+=" ".repeat(d-i)+">",r++,n=f+1,i=d+1,s=t[n]===" "||t[n]==="	"?i+1:i}if(r===0)return{depth:r,expanded:t,keptIndent:t,content:t};let c="",p="";for(;(t[n]===" "||t[n]==="	")&&i<s+4;){let f=pr(t[n],i);c+=" ".repeat(f),p+=i<s&&f>1?" ".repeat(f):t[n],i+=f,n++}let g=t.slice(n);return{depth:r,expanded:o+c+g,keptIndent:o+p+g,content:" ".repeat(Math.max(0,i-s))+g}}function pr(t,e){return t==="	"?4-e%4:1}function yo(t,e){let n="";for(let i=0;i<t.length;i++){if(t[i]==="`"){let r=e.inline.code.exec(t.slice(i));if(r){n+=r[0],i+=r[0].length-1;continue}}if(t[i]==="\\"&&(t[i+1]==="["||t[i+1]==="]")){n+=t[i+1],i++;continue}n+=t[i]}return n}function dr(t,e,n,i,r){let s=e.href,o=e.title||null,c=yo(t[1],r),p=t[0].charAt(0)==="!",g=i.state.inLink,f=i.state.linkEmitted,d=i.state.inRawBlock;i.state.inLink=!0,i.state.linkEmitted=!1;let A=i.inlineTokens(c),m=i.state.linkEmitted;if(i.state.linkEmitted=f,i.state.inLink=g,!p){if(m){i.state.inRawBlock=d;return}i.state.linkEmitted=!0}return{type:p?"image":"link",raw:n,href:s,title:o,text:c,tokens:A}}function vo(t,e,n,i){let r=t.match(n.other.indentCodeCompensation);if(r===null)return e;let s=r[1].length;return e.split(`
`).map(o=>{let c=o.match(n.other.beginningSpace);if(c===null)return o;let[p]=c,g=p.indexOf("	");if(g!==-1&&g<s){if(i)return" ".repeat(4-s)+o.slice(g+1);if(t[s]==="~")return o}return o.slice(Math.min(p.length,s))}).join(`
`)}function hr(t,e,n){let i=t,r;for(;!e.test(i)&&(r=n.other.nestedBlockMarker.exec(i));)i=i.slice(r[0].length);return i}function fr(t,e,n,i){if(!e.includes("<"))return!1;for(let r=0;r<e.length;r++){if(e[r]==="\\"){r++;continue}if(e[r]==="`"){let c=i.inline.code.exec(e.slice(r));if(c){r+=c[0].length-1;continue}}if(e[r]!=="<")continue;let s=t.slice(n+r),o=i.inline.tag.exec(s)||i.inline.autolink.exec(s);if(o){if(o[0].length>e.length-r)return!0;r+=o[0].length-1}}return!1}var at=class{constructor(t){W(this,"options");W(this,"rules");W(this,"lexer");this.options=t||lt}space(t){let e=this.rules.block.newline.exec(t);if(e&&e[0].length>0)return{type:"space",raw:e[0]}}code(t){var n,i;if(!this.options.pedantic&&((i=(n=this.lexer)==null?void 0:n.state.lastToken)==null?void 0:i.type)==="def")return;let e=this.rules.block.code.exec(t);if(e){let r=this.options.pedantic?e[0]:cr(e[0]),s=r.replace(this.rules.other.codeRemoveIndent,"");return{type:"code",raw:r,codeBlockStyle:"indented",text:s}}}fences(t){let e=this.rules.block.fences.exec(t);if(e){let n=e[0],i=vo(n,e[3]||"",this.rules,this.lexer.state.top&&!this.lexer.state.inBlockquote);e[3]!==void 0&&(i===""||i.endsWith(`
`))&&(i+=`
`);let r=e[2];if(r){let s=0,o=r.length;for(;s<o&&(r[s]===" "||r[s]==="	");)s++;for(;o>s&&(r[o-1]===" "||r[o-1]==="	");)o--;r=r.slice(s,o).replace(this.rules.inline.anyPunctuation,"$1")}return{type:"code",raw:n,lang:r,text:i}}}heading(t){let e=this.rules.block.heading.exec(t);if(e){let n=e[2].trim();if(this.rules.other.endingHash.test(n)){let i=$e(n,"#");(this.options.pedantic||!i||this.rules.other.endingSpaceTabChar.test(i))&&(n=i.trim())}return{type:"heading",raw:$e(e[0],`
`),depth:e[1].length,text:n,tokens:this.lexer.inline(n)}}}hr(t){let e=this.rules.block.hr.exec(t);if(e)return{type:"hr",raw:$e(e[0],`
`)}}blockquote(t){let e=this.rules.block.blockquote.exec(t);if(e){let n=$e(e[0],`
`).split(`
`),i="",r="",s=[];for(;n.length>0;){let o=!1,c=[],p;for(p=0;p<n.length;p++)if(this.rules.other.blockquoteStart.test(n[p]))c.push(n[p]),o=!0;else if(!o)c.push(n[p]);else break;n=n.slice(p);let g=c.join(`
`),f=(this.lexer.state.top&&!this.lexer.state.inBlockquote&&g.includes("	")?ko(c):g).replace(this.rules.other.blockquoteMarkerWhitespace,(_,b,w)=>w.startsWith(" ")?b+" "+w.slice(1):b+Mt(w,b.length)).replace(this.rules.other.blockquoteSetextReplace,`
    $1`).replace(this.rules.other.blockquoteSetextReplace2,"");i=i?`${i}
${g}`:g,r=r?`${r}
${f}`:f;let d=this.lexer.state.top,A=this.lexer.state.inBlockquote,m=this.lexer.state.lastToken;if(this.lexer.state.top=!0,this.lexer.state.inBlockquote=!0,this.lexer.blockTokens(f,s,!0),this.lexer.state.top=d,this.lexer.state.inBlockquote=A,n.length===0)break;let k=s.length-1;for(;!this.options.pedantic&&k>=0&&s[k].type==="space";)k--;let T=s[k],v=s.slice(k+1).map(_=>_.raw).join("");if((T==null?void 0:T.type)==="code"||(T==null?void 0:T.type)==="heading"||(T==null?void 0:T.type)==="hr"||(T==null?void 0:T.type)==="html"||(T==null?void 0:T.type)==="table")break;if((T==null?void 0:T.type)==="blockquote"){let _=T,b=n.join(`
`),w=_.raw+v+`
`+b.replace(this.rules.other.blockquoteSetextReplace2,"");this.lexer.state.inBlockquote=!0,this.lexer.state.lastToken=s[k-1];let j=this.blockquote(w);this.lexer.state.inBlockquote=A,this.lexer.state.lastToken=m,s.splice(k,s.length-k,j);let L=w.substring(j.raw.length).replace(/^\n/,""),D=L?L.split(`
`).length:0,X=D?n.slice(0,-D):n;if(X.length>0&&(i=`${i}
${X.join(`
`)}`),r=r.substring(0,r.length-v.length-_.text.length)+j.text,n=n.slice(X.length),n.length>0&&this.rules.other.blockquoteStart.test(n[0]))continue;break}else if((T==null?void 0:T.type)==="list"){let _=T,b=_.raw+v+`
`+n.join(`
`);this.lexer.state.inBlockquote=!0,this.lexer.state.lastToken=s[k-1];let w=this.list(b);this.lexer.state.top=d,this.lexer.state.inBlockquote=A,this.lexer.state.lastToken=m,s.splice(k,s.length-k,w);let j=_.raw.length+v.length,L=w.raw.length>j?b.slice(j+1,w.raw.length).split(`
`).length:0;if(L>0){let D=n.slice(0,L).join(`
`);i=`${i}
${D}`,r=`${r}
${D}`}if(n=n.slice(L),n.length>0&&!this.rules.other.blockquoteStart.test(n[0]))break;continue}}return{type:"blockquote",raw:i,tokens:s,text:r}}}list(t){var n;let e=this.rules.block.list.exec(t);if(e){if(!this.options.pedantic&&((n=this.lexer.state.lastToken)==null?void 0:n.type)==="text"&&!this.rules.other.listInterruptsParagraph.test(t))return;let i=t,r=()=>i.length-t.length,s=e[1].trim(),o=s.length>1,c={type:"list",raw:"",ordered:o,start:o?+s.slice(0,-1):"",loose:!1,items:[]};s=o?`\\d{1,9}\\${s.slice(-1)}`:`\\${s}`,this.options.pedantic&&(s=o?s:"[*+-]");let p=this.rules.other.listItemRegex(s),g=!1;for(;t;){let m=!1,k="";if(!(e=p.exec(t))||this.rules.block.hr.test(t))break;let T=r();t=t.substring(e[0].length);let v=e[2].split(`
`,1)[0],_=e[1].length,b=this.options.pedantic?Mt(v,_):v.replace(this.rules.other.leadingSpaceTab,X=>Mt(X,_)),w=t.split(`
`,1)[0],j=!b.trim(),L=0;if(this.options.pedantic?(L=2,k=b.trimStart()):j?L=_+1:(L=b.search(this.rules.other.nonSpaceChar),L=L>4?1:L,k=b.slice(L),b=k,L+=_),j&&this.rules.other.blankLine.test(w)&&(t=t.substring(w.length+1),m=!0),!m){let X=this.rules.other.nextBulletRegex(L),P=this.rules.other.hrRegex(L),M=this.rules.other.fencesBeginRegex(L),C=this.options.pedantic?this.rules.other.pedanticHeadingBeginRegex(L):this.rules.other.headingBeginRegex(L),Y=this.rules.other.htmlBeginRegex(L),ae=this.rules.other.blockquoteBeginRegex(L),$=!1,oe=this.options.pedantic?-2:-1,he=0,be=0;for(;t;){let z=t.split(`
`,1)[0],B;if(w=z,this.options.pedantic?(w=w.replace(this.rules.other.listReplaceNesting,"  "),B=w):B=w.replace(this.rules.other.leadingSpaceTab,H=>Mt(H)),M.test(w)||C.test(w)||Y.test(w)||ae.test(w)||X.test(w)||P.test(w))break;if(B.search(this.rules.other.nonSpaceChar)>=L||!w.trim())k+=`
`+B.slice(L),$=!1;else{if(j)break;if(oe>-2&&be<=k.length){for(let U of k.slice(be).split(`
`)){let ie=U.search(this.rules.other.nonSpaceChar);if(oe>=0&&ie>=0&&(ie>=oe+4||!this.rules.other.listTextInterrupt.test(U.slice(ie))))continue;oe=-1;let ce=U.includes("	")?U:hr(U,P,this.rules),ve=ce.search(this.rules.other.nonSpaceChar);if(ve<0||ve>3)continue;let qe=ce.slice(ve);if(!this.rules.other.listTextInterrupt.test(qe))oe=U.length-qe.length,he=ce===U?oe+4:0;else if("`~<".includes(qe[0])){oe=-2;break}}be=k.length+1}let H=b;if(!this.options.pedantic&&!k.includes(`
`)&&!b.includes("	")&&(H=hr(b,P,this.rules),!H.trim()))break;let _e=H.replace(this.rules.other.tabCharGlobal,"    ").search(this.rules.other.nonSpaceChar)>=4;if(_e&&oe<0||M.test(H)||C.test(H)||Y.test(H)||P.test(H))break;if(!this.options.pedantic&&!$){let U=b.replace(this.rules.other.nestedContainerMarkers,"");if(this.rules.block.fences.test(U)||this.rules.block.heading.test(U)||this.rules.block.hr.test(U))break}let we=!this.options.pedantic&&this.rules.other.listSetextUnderline.test(w)&&(_e||!w.includes("	")&&this.rules.block.lheading.test(`${b}
${w}`))?" ".repeat(_e?he:4)+w.trimStart():w,ye=!this.options.pedantic&&!$&&B.startsWith("    ")?this.rules.block.list.exec(b):null;if(ye!=null&&ye[2]){let U=ye[1].length,ie=ye[2].replace(this.rules.other.leadingSpaceTab,ve=>Mt(ve,U)),ce=ie.search(this.rules.other.nonSpaceChar);ce>0&&ce<=4&&!this.rules.other.nestedBlockMarker.test(ie.slice(ce))&&B.search(this.rules.other.nonSpaceChar)>=U+ce&&this.rules.other.listInterruptsParagraph.test(B.slice(U+ce))&&(we=`    ${B}`)}k+=`
`+we,be=k.length+1,$=!0}j=!w.trim(),t=t.substring(z.length+1),b=B.slice(L)}}let D=i.slice(T,r());c.loose||(g?c.loose=!0:this.rules.other.doubleBlankLine.test(D)&&(g=!0)),c.items.push({type:"list_item",raw:D,task:!!this.options.gfm&&this.rules.other.listIsTask.test(k),loose:!1,text:k,tokens:[]})}let f=c.items.at(-1);if(f)f.raw=f.raw.trimEnd(),f.text=f.text.trimEnd();else return;c.raw=i.slice(0,r()).trimEnd();let d=[],A=this.lexer.state.top;for(let m of c.items)if(this.lexer.state.top=!1,d.push(this.lexer.inlineQueue.length),m.tokens=this.lexer.blockTokens(m.text,[]),!c.loose){let k=m.tokens.filter(v=>v.type==="space"),T=k.length>0&&k.some(v=>this.rules.other.anyLine.test(v.raw));c.loose=T}this.lexer.state.top=A;for(let m=0;m<c.items.length;m++){let k=c.items[m],T=k.tokens[0];if(k.task&&((T==null?void 0:T.type)==="text"||(T==null?void 0:T.type)==="paragraph")){k.text=k.text.replace(this.rules.other.listReplaceTask,""),T.raw=T.raw.replace(this.rules.other.listReplaceTask,""),T.text=T.text.replace(this.rules.other.listReplaceTask,"");let v=this.lexer.inlineQueue;for(let b=d[m];b<v.length;b++)if(v[b].tokens===T.tokens){v[b].src=v[b].src.replace(this.rules.other.listReplaceTask,"");break}let _=this.rules.other.listTaskCheckbox.exec(k.raw);if(_){let b={type:"checkbox",raw:_[0]+" ",checked:_[0]!=="[ ]"};k.checked=b.checked,c.loose?k.tokens[0]&&["paragraph","text"].includes(k.tokens[0].type)&&"tokens"in k.tokens[0]&&k.tokens[0].tokens?(k.tokens[0].raw=b.raw+k.tokens[0].raw,k.tokens[0].text=b.raw+k.tokens[0].text,k.tokens[0].tokens.unshift(b)):k.tokens.unshift({type:"paragraph",raw:b.raw,text:b.raw,tokens:[b]}):k.tokens.unshift(b)}}else k.task&&(k.task=!1)}if(c.loose)for(let m of c.items){m.loose=!0;for(let k of m.tokens)k.type==="text"&&(k.type="paragraph")}return c}}html(t){var n;let e=this.rules.block.html.exec(t);if(e){let i=(n=this.lexer.state.lastToken)==null?void 0:n.type;if(!this.options.pedantic&&(i==="paragraph"||i==="text")&&!this.rules.other.htmlBeginRegex(4).test(t))return;let r=cr(e[0]);return{type:"html",block:!0,raw:r,pre:e[1]==="pre"||e[1]==="script"||e[1]==="style",text:r}}}def(t){let e=this.rules.block.def.exec(t);if(e){if(!this.rules.other.startAngleBracket.test(e[2])&&ur(e[2],"()")!==-1)return;let n=dn(e[1],this.options.pedantic),i=e[2]?e[2].replace(this.rules.other.hrefBrackets,"$1").replace(this.rules.inline.anyPunctuation,"$1"):"",r=e[3]?e[3].substring(1,e[3].length-1).replace(this.rules.inline.anyPunctuation,"$1"):e[3];return{type:"def",tag:n,raw:$e(e[0],`
`),href:i,title:r}}}table(t){let e,n;if(this.options.gfm&&!this.options.pedantic){let o=this.rules.other.tableHeader.exec(t);if(!o||!this.rules.other.tableDelimiter.test(o[2])||(e=Hn(o[1]),n=o[2].replace(this.rules.other.tableAlignChars,"").split("|"),e.length!==n.length))return}let i=this.rules.block.table.exec(t);if(!i||!this.rules.other.tableDelimiter.test(i[2]))return;e??(e=Hn(i[1])),n??(n=i[2].replace(this.rules.other.tableAlignChars,"").split("|"));let r=this.rules.other.tableContent.test(i[3]??"")?i[3].replace(this.rules.other.tableRowBlankLine,"").split(`
`):[],s={type:"table",raw:$e(i[0],`
`),header:[],align:[],rows:[]};if(e.length===n.length){for(let o of n)this.rules.other.tableAlignRight.test(o)?s.align.push("right"):this.rules.other.tableAlignCenter.test(o)?s.align.push("center"):this.rules.other.tableAlignLeft.test(o)?s.align.push("left"):s.align.push(null);for(let o=0;o<e.length;o++)s.header.push({text:e[o],tokens:this.lexer.inline(e[o]),header:!0,align:s.align[o]});for(let o of r)s.rows.push(Hn(o,s.header.length).map((c,p)=>({text:c,tokens:this.lexer.inline(c),header:!1,align:s.align[p]})));return s}}lheading(t){var n,i;let e=(!this.options.pedantic&&((i=(n=this.lexer)==null?void 0:n.state.lastToken)==null?void 0:i.type)==="def"?this.rules.block.lheadingAfterDef:this.rules.block.lheading).exec(t);if(e){let r=e[1].trim();return{type:"heading",raw:$e(e[0],`
`),depth:e[2].charAt(0)==="="?1:2,text:r,tokens:this.lexer.inline(r)}}}paragraph(t){let e=this.rules.block.paragraph.exec(t);if(e){let n=e[1].charAt(e[1].length-1)===`
`?e[1].slice(0,-1):e[1];return{type:"paragraph",raw:e[0],text:n,tokens:this.lexer.inline(n)}}}text(t){let e=this.rules.block.text.exec(t);if(e){let n=e[0],i=e[0],r=this.rules.other.textIndentedContinuation.exec(t.slice(n.length));return r&&(n+=r[0],i+=r[0].replace(this.rules.other.codeRemoveIndent,"")),{type:"text",raw:n,text:i,tokens:this.lexer.inline(i)}}}escape(t){if(t.charCodeAt(0)!==92)return;let e=this.rules.inline.escape.exec(t);if(e)return{type:"escape",raw:e[0],text:e[1]}}tag(t){if(t.charCodeAt(0)!==60)return;let e=this.rules.inline.tag.exec(t);if(e)return!this.lexer.state.inLink&&this.rules.other.startATag.test(e[0])?this.lexer.state.inLink=!0:this.lexer.state.inLink&&this.rules.other.endATag.test(e[0])&&(this.lexer.state.inLink=!1),!this.lexer.state.inRawBlock&&this.rules.other.startPreScriptTag.test(e[0])?this.lexer.state.inRawBlock=!0:this.lexer.state.inRawBlock&&this.rules.other.endPreScriptTag.test(e[0])&&(this.lexer.state.inRawBlock=!1),{type:"html",raw:e[0],inLink:this.lexer.state.inLink,inRawBlock:this.lexer.state.inRawBlock,block:!1,text:e[0]}}link(t){if(this.lexer.state.linkParenPossible===!1)return;let e=t.charCodeAt(0);if(e!==91&&e!==33)return;let n=this.rules.inline.link.exec(t);if(n){let i=n[0].charAt(0)==="!"?2:1;if(!this.options.pedantic&&fr(t,n[1],i,this.rules))return;let r=n[2].trim();if(!this.options.pedantic&&this.rules.other.startAngleBracket.test(r)){if(!this.rules.other.endAngleBracket.test(r))return;let p=$e(r.slice(0,-1),"\\");if((r.length-p.length)%2===0)return}else{let p=ur(n[2],"()");if(p===-2)return;if(p>-1){let g=(n[0].indexOf("!")===0?5:4)+n[1].length+p;n[2]=n[2].substring(0,p),n[0]=n[0].substring(0,g).trim(),n[3]=""}}let s=$e(n[0].slice(0,-1),"\\");if((n[0].length-s.length)%2===0)return;let o=n[2],c="";if(this.options.pedantic){let p=this.rules.other.pedanticHrefTitle.exec(o);p&&(o=p[1],c=p[3])}else c=n[3]?n[3].slice(1,-1):"";return this.options.pedantic&&(o=o.trim()),this.rules.other.startAngleBracket.test(o)&&(this.options.pedantic&&!this.rules.other.endAngleBracket.test(r)?o=o.slice(1):o=o.slice(1,-1)),dr(n,{href:o&&o.replace(this.rules.inline.anyPunctuation,"$1"),title:c&&c.replace(this.rules.inline.anyPunctuation,"$1")},n[0],this.lexer,this.rules)}}reflink(t,e){let n=t.charCodeAt(0);if(n!==91&&n!==33)return;let i;if((i=this.rules.inline.reflink.exec(t))||(i=this.rules.inline.nolink.exec(t))){let r=i[0].charAt(0)==="!"?2:1;if(!this.options.pedantic&&fr(t,i[1],r,this.rules))return;let s=e[dn(i[2]||i[1],this.options.pedantic)];if(!s){let o=i[0].charAt(0);return{type:"text",raw:o,text:o}}return dr(i,s,i[0],this.lexer,this.rules)}}emStrong(t,e,n=""){let i=this.rules.inline.emStrongLDelim.exec(t);if(!i||!i[1]&&!i[2]&&!i[3]&&!i[4])return;let r=i[0][0],s=n===r,o=e.length-t.length,c=o;for(;!this.options.pedantic&&c>0&&e[c-1]===r;)c--;let p=[...e.slice(Math.max(0,c-2),c)].at(-1)??"",g=p==="*"||p==="_"||!!this.rules.inline.punctuation.exec(p);c<o&&(n=p);let f=c<o?g:n==="*"||n==="_"||!!this.rules.inline.punctuation.exec(n);if(i[4]&&n.match(this.rules.other.unicodeAlphaNumeric))return;let d=i[1]||i[3]||"";if(!d||!n||f){let A=[...i[0]].length-1,m,k,T=A,v=0,_=o-c+A,b=!this.options.pedantic&&!!p.trim()&&(!!d||r==="*"&&!g);if(r!=="*"&&r!=="_")return;let w=r==="*"?this.rules.inline.emStrongRDelimAst:this.rules.inline.emStrongRDelimUnd,j=Mr(this,e,r),L=e.length-t.length+A;if(j<L)return;e=e.slice(-1*t.length+A);let D=j-L;for(w.lastIndex=0;(i=w.exec(e))!==null&&!(i.index>D);){if(m=i[1]||i[2]||i[3]||i[4]||i[5]||i[6],!m)continue;k=[...m].length;let X=k>T-A;if(i[3]||i[4]){T+=k;continue}else if((i[5]||i[6]||b&&X)&&_%3&&!((_+k)%3)){if(s&&(i[5]||i[6]))break;v+=k;continue}if(T-=k,T>0)continue;k=Math.min(k,k+T+v);let P=[...i[0]][0].length,M=t.slice(0,A+i.index+P+k);if(Math.min(A,k)%2){let Y=M.slice(1,-1);return{type:"em",raw:M,text:Y,tokens:this.lexer.inlineTokens(Y)}}let C=M.slice(2,-2);return{type:"strong",raw:M,text:C,tokens:this.lexer.inlineTokens(C)}}}}codespan(t){if(t.charCodeAt(0)!==96)return;let e=this.rules.inline.code.exec(t);if(e){let n=e[2].replace(this.rules.other.newLineCharGlobal," "),i=this.rules.other.nonSpaceChar.test(n),r=this.rules.other.startingSpaceChar.test(n)&&this.rules.other.endingSpaceChar.test(n);return i&&r&&(n=n.substring(1,n.length-1)),{type:"codespan",raw:e[0],text:n}}}br(t){let e=t.charCodeAt(0);if(e!==32&&e!==92&&e!==10)return;let n=this.rules.inline.br.exec(t);if(n)return{type:"br",raw:n[0]}}del(t,e,n=""){if(t.charCodeAt(0)!==126)return;let i=this.rules.inline.delLDelim.exec(t);if(i&&(!i[1]||!n||this.rules.inline.punctuation.exec(n))){let r=[...i[0]].length-1,s,o,c=r,p=this.rules.inline.delRDelim,g=Pr(this,e),f=e.length-t.length+r;if(g<f)return;e=e.slice(-1*t.length+r);let d=g-f;for(p.lastIndex=0;(i=p.exec(e))!==null&&!(i.index>d);){if(s=i[1]||i[2]||i[3]||i[4]||i[5]||i[6],!s||(o=[...s].length,o!==r))continue;if(i[3]||i[4]){c+=o;continue}if(c-=o,c>0)continue;o=Math.min(o,o+c);let A=[...i[0]][0].length,m=t.slice(0,r+i.index+A+o),k=m.slice(r,-r);return{type:"del",raw:m,text:k,tokens:this.lexer.inlineTokens(k)}}}}autolink(t){if(t.charCodeAt(0)!==60)return;let e=this.rules.inline.autolink.exec(t);if(e){let n,i;return e[2]==="@"?(n=e[1],i="mailto:"+n):(n=e[1],i=n),{type:"link",raw:e[0],text:n,href:i,autolink:!0,tokens:[{type:"text",raw:n,text:n}]}}}url(t){var n;let e;if(e=this.rules.inline.url.exec(t)){let i,r;if(e[2]==="@")i=e[0],r="mailto:"+i;else{let s;do s=e[0],e[0]=((n=this.rules.inline._backpedal.exec(e[0]))==null?void 0:n[0])??"";while(s!==e[0]);i=e[0],e[1]==="www."?r="http://"+e[0]:r=e[0]}return{type:"link",raw:e[0],text:i,href:r,autolink:!0,tokens:[{type:"text",raw:i,text:i}]}}}inlineText(t){let e=this.rules.inline.text.exec(t);if(e){let n=this.lexer.state.inRawBlock;return{type:"text",raw:e[0],text:n?e[0]:xo(e[0]),escaped:n}}}},je,zr,Xn,$r,Br,st,Ee=(st=class{constructor(e){Mi(this,je);W(this,"tokens");W(this,"options");W(this,"state");W(this,"inlineQueue");W(this,"tokenizer");this.tokens=[],this.tokens.links=Object.create(null),this.options=e||lt,this.options.tokenizer=this.options.tokenizer||new at,this.tokenizer=this.options.tokenizer,this.tokenizer.options=this.options,this.tokenizer.lexer=this,this.inlineQueue=[],this.state={inLink:!1,inRawBlock:!1,linkEmitted:!1,linkParenPossible:!0,top:!0,inBlockquote:!1};let n={other:q,block:sn.normal,inline:Dt.normal};this.options.pedantic?(n.block=sn.pedantic,n.inline=Dt.pedantic):this.options.gfm&&(n.block=sn.gfm,this.options.breaks?n.inline=Dt.breaks:n.inline=Dt.gfm),this.tokenizer.rules=n}static get rules(){return{block:sn,inline:Dt}}static lex(e,n){return new st(n).lex(e)}static lexInline(e,n){let i=new st(n);return e.includes("\r")&&(e=e.replace(q.carriageReturn,`
`)),i.inlineTokens(e)}lex(e){e=e.replace(q.carriageReturn,`
`),this.blockTokens(e,this.tokens);for(let n=0;n<this.inlineQueue.length;n++){let i=this.inlineQueue[n];this.state.inRawBlock=!1,this.inlineTokens(i.src,i.tokens)}return this.inlineQueue=[],this.tokens}blockTokens(e,n=[],i=!1){var p,g,f;this.tokenizer.lexer=this;let r=this.state.lastToken;this.options.pedantic&&(e=e.replace(q.tabCharGlobal,"    ").replace(q.spaceLine,""));let s=1/0,o,c=this.options.gfm&&!this.options.pedantic&&this.tokenizer.paragraph===at.prototype.paragraph;for(;e;){if(e.length<s)s=e.length;else{this.infiniteLoopError(e.charCodeAt(0));break}this.state.lastToken=n.at(-1);let d;if((g=(p=this.options.extensions)==null?void 0:p.block)!=null&&g.some(m=>(d=m.call({lexer:this},e,n))?(e=e.substring(d.raw.length),n.push(d),!0):!1))continue;if(d=this.tokenizer.space(e)){e=e.substring(d.raw.length);let m=n.at(-1);d.raw.length===1&&m!==void 0?m.raw+=`
`:n.push(d);continue}if(d=this.tokenizer.code(e)){e=e.substring(d.raw.length);let m=n.at(-1);(m==null?void 0:m.type)==="paragraph"||(m==null?void 0:m.type)==="text"?(m.raw+=(m.raw.endsWith(`
`)?"":`
`)+d.raw,m.text+=`
`+d.text,this.inlineQueue.at(-1).src=m.text):n.push(d);continue}if(d=this.tokenizer.fences(e)){e=e.substring(d.raw.length),n.push(d);continue}if(d=this.tokenizer.heading(e)){e=e.substring(d.raw.length),n.push(d);continue}if(d=this.tokenizer.hr(e)){e=e.substring(d.raw.length),n.push(d);continue}if(d=this.tokenizer.blockquote(e)){e=e.substring(d.raw.length),n.push(d);continue}if(d=this.tokenizer.list(e)){e=e.substring(d.raw.length),n.push(d);continue}if(d=this.tokenizer.html(e)){e=e.substring(d.raw.length),n.push(d);continue}if(d=this.tokenizer.def(e)){e=e.substring(d.raw.length);let m=n.at(-1);(m==null?void 0:m.type)==="paragraph"||(m==null?void 0:m.type)==="text"?(m.raw+=(m.raw.endsWith(`
`)?"":`
`)+d.raw,m.text+=`
`+d.raw,this.inlineQueue.at(-1).src=m.text):(this.tokens.links[d.tag]||(this.tokens.links[d.tag]={href:d.href,title:d.title}),n.push(d));continue}if(d=this.tokenizer.table(e)){e=e.substring(d.raw.length),n.push(d);continue}if(d=this.tokenizer.lheading(e)){e=e.substring(d.raw.length),n.push(d);continue}let A=e;if((f=this.options.extensions)!=null&&f.startBlock){let m=1/0,k=e.slice(1),T;this.options.extensions.startBlock.forEach(v=>{T=v.call({lexer:this},k),typeof T=="number"&&T>=0&&(m=Math.min(m,T))}),m<1/0&&m>=0&&(A=e.substring(0,m+1))}if(this.state.top&&(d=this.tokenizer.paragraph(A))){let m=n.at(-1);(i||m===o&&c)&&(m==null?void 0:m.type)==="paragraph"?(m.raw+=(m.raw.endsWith(`
`)?"":`
`)+d.raw,m.text+=`
`+d.text,this.inlineQueue.pop(),this.inlineQueue.at(-1).src=m.text,o=m):(n.push(d),o=d),i=A.length!==e.length,e=e.substring(d.raw.length);continue}if(d=this.tokenizer.text(e)){e=e.substring(d.raw.length);let m=n.at(-1);(m==null?void 0:m.type)==="text"?(m.raw+=(m.raw.endsWith(`
`)?"":`
`)+d.raw,m.text+=`
`+d.text,this.inlineQueue.pop(),this.inlineQueue.at(-1).src=m.text):n.push(d);continue}if(e){this.infiniteLoopError(e.charCodeAt(0));break}}return this.state.top=!0,this.state.lastToken=r,n}inline(e,n=[]){return this.inlineQueue.push({src:e,tokens:n}),n}linkInText(e){if(!e.includes("["))return!1;let n=this.tokenizer.rules.inline.link;for(let i of e.matchAll(this.tokenizer.rules.inline.blockSkip))if(n.test(i[0])&&e.charAt(i.index-1)!=="!")return!0;for(let i of e.matchAll(this.tokenizer.rules.inline.reflinkSearch)){let r=i[0],s=r.lastIndexOf("[");if(!(r.charAt(0)==="!"||!Object.hasOwn(this.tokens.links,dn(r.slice(s+1,-1),this.options.pedantic)))&&!(s>1&&this.linkInText(r.slice(1,s-1))))return!0}return!1}inlineTokens(e,n=[]){this.tokenizer.lexer=this;let i=this.state.linkParenPossible;this.state.linkParenPossible=e.includes(")");try{return xt(this,je,zr).call(this,e,n)}finally{this.state.linkParenPossible=i}}infiniteLoopError(e){let n="Infinite loop on byte: "+e;if(this.options.silent)console.error(n);else throw new Error(n)}},je=new WeakSet,zr=function(e,n){var s;let i=e.includes("*")||e.includes("_")||e.includes("~"),r=i||(s=this.options.hooks)!=null&&s.emStrongMask||this.tokenizer.emStrong!==at.prototype.emStrong||this.tokenizer.del!==at.prototype.del?xt(this,je,Br).call(this,e):e;if(!i)return xt(this,je,Xn).call(this,e,r,n);bo(this.tokenizer,r);try{return xt(this,je,Xn).call(this,e,r,n)}finally{_o(this.tokenizer)}},Xn=function(e,n,i){var c,p,g;let r=!1,s="",o=1/0;for(;e;){if(e.length<o)o=e.length;else{this.infiniteLoopError(e.charCodeAt(0));break}r||(s=""),r=!1;let f;if((p=(c=this.options.extensions)==null?void 0:c.inline)!=null&&p.some(m=>(f=m.call({lexer:this},e,i))?(e=e.substring(f.raw.length),i.push(f),!0):!1))continue;if(f=this.tokenizer.escape(e)){e=e.substring(f.raw.length),i.push(f);continue}if(f=this.tokenizer.tag(e)){e=e.substring(f.raw.length),i.push(f);continue}if(f=this.tokenizer.link(e)){e=e.substring(f.raw.length),i.push(f);continue}if(f=this.tokenizer.reflink(e,this.tokens.links)){e=e.substring(f.raw.length);let m=i.at(-1);f.type==="text"&&(m==null?void 0:m.type)==="text"?(m.raw+=f.raw,m.text+=f.text):i.push(f);continue}let d=e[0];if(d==="*"||d==="_"){let m=n.length-e.length;if(Mr(this.tokenizer,n,d)<=m){let k=1;for(;k<e.length&&e.charCodeAt(k)===d.charCodeAt(0);)k++;let T=e.substring(0,k),v=i.at(-1);(v==null?void 0:v.type)==="text"&&!!v.escaped===this.state.inRawBlock?(v.raw+=T,v.text+=T):i.push({type:"text",raw:T,text:T,escaped:this.state.inRawBlock}),e=e.substring(k),s=d,r=!0;continue}}else if(d==="~"){let m=n.length-e.length;if(Pr(this.tokenizer,n)<=m){let k=1;for(;k<e.length&&e.charCodeAt(k)===126;)k++;let T=e.substring(0,k),v=i.at(-1);(v==null?void 0:v.type)==="text"&&!!v.escaped===this.state.inRawBlock?(v.raw+=T,v.text+=T):i.push({type:"text",raw:T,text:T,escaped:this.state.inRawBlock}),e=e.substring(k),s=d,r=!0;continue}}if(f=this.tokenizer.emStrong(e,n,s)){e=e.substring(f.raw.length),i.push(f);continue}if(f=this.tokenizer.codespan(e)){e=e.substring(f.raw.length),i.push(f);continue}if(f=this.tokenizer.br(e)){e=e.substring(f.raw.length),i.push(f);continue}if(f=this.tokenizer.del(e,n,s)){e=e.substring(f.raw.length),i.push(f);continue}if(f=this.tokenizer.autolink(e)){e=e.substring(f.raw.length),i.push(f);continue}if(!this.state.inLink&&(f=this.tokenizer.url(e))){e=e.substring(f.raw.length),i.push(f);continue}let A=e;if((g=this.options.extensions)!=null&&g.startInline){let m=1/0,k=e.slice(1),T;this.options.extensions.startInline.forEach(v=>{T=v.call({lexer:this},k),typeof T=="number"&&T>=0&&(m=Math.min(m,T))}),m<1/0&&m>=0&&(A=e.substring(0,m+1))}if(f=this.tokenizer.inlineText(A)){e=e.substring(f.raw.length),f.raw.slice(-1)!=="_"&&(s=f.raw.slice(-1)),r=!0;let m=i.at(-1);(m==null?void 0:m.type)==="text"?(m.raw+=f.raw,m.text+=f.text):i.push(f);continue}if(e){this.infiniteLoopError(e.charCodeAt(0));break}}return i},$r=function(e,n){let{blockSkip:i,tag:r,autolink:s}=this.tokenizer.rules.inline,o="",c=0,p;for(i.lastIndex=0;p=i.exec(e);){let g=p.index+(p[2]?p[2].length:0),f=p.index+p[0].length;if(e.charAt(g)==="<"){let d=n.slice(g),A=r.exec(d)||s.exec(d);if(!A){i.lastIndex=g+1;continue}f=g+A[0].length,i.lastIndex=f}o+=e.slice(c,g)+"["+"a".repeat(f-g-2)+"]",c=f}return o+e.slice(c)},Br=function(e){var i,r;let n=e;if(this.tokens.links&&e.includes("[")){let s=this.tokenizer.rules.inline.reflinkSearch,o=c=>{let p=c.lastIndexOf("[");if(!Object.hasOwn(this.tokens.links,dn(c.slice(p+1,-1),this.options.pedantic)))return c;if(p>1&&c.charAt(0)!=="!"){let g=c.slice(1,p-1);if(this.linkInText(g))return"["+g.replace(s,o)+"]["+"a".repeat(c.length-p-2)+"]"}return"["+"a".repeat(c.length-2)+"]"};n=n.replace(s,o)}return n=n.replace(this.tokenizer.rules.inline.anyPunctuationOutsideCode,(s,o,c)=>c?"+".repeat(s.length):o?o+s.slice(o.length,-o.length).replace(/`/g,"+")+o:s),n=xt(this,je,$r).call(this,n,e),n=((r=(i=this.options.hooks)==null?void 0:i.emStrongMask)==null?void 0:r.call({lexer:this},n))??n,n},st);function Kn(t,e=!1){let n;for(let i=0;i<t.length;i++){let r=t[i],s=r;if(r.type==="codespan"||r.type==="escape"||e&&r.type==="text"){let o=me(r.text,!0);o!==r.text&&(s={...r,text:o})}else if(r.type==="link"&&r.autolink){let o=me(r.text,!0),c=r.tokens,p=c&&(c.length===1&&c[0].type==="text"&&c[0].text===r.text?o!==r.text?[{...c[0],text:o}]:c:Kn(c,!0));(o!==r.text||p!==c)&&(s=p!==c?{...r,text:o,tokens:p}:{...r,text:o})}else if("tokens"in r&&r.tokens){let o=Kn(r.tokens,e);o!==r.tokens&&(s={...r,tokens:o})}s!==r?(n||(n=t.slice(0,i)),n.push(s)):n&&n.push(r)}return n||t}var hn=class{constructor(t){W(this,"options");W(this,"parser");this.options=t||lt}space(t){return""}code({text:t,lang:e,escaped:n}){var s;let i=(s=(e||"").trim().match(q.notSpaceStart))==null?void 0:s[0],r=t?t.replace(q.endingNewline,"")+`
`:"";return i?'<pre><code class="language-'+me(i)+'">'+(n?r:me(r,!0))+`</code></pre>
`:"<pre><code>"+(n?r:me(r,!0))+`</code></pre>
`}blockquote({tokens:t}){return`<blockquote>
${this.parser.parse(t)}</blockquote>
`}html({text:t}){return t}def(t){return""}heading({tokens:t,depth:e}){return`<h${e}>${this.parser.parseInline(t)}</h${e}>
`}hr(t){return`<hr>
`}list(t){let e=t.ordered,n=t.start,i="";for(let o=0;o<t.items.length;o++){let c=t.items[o];i+=this.listitem(c)}let r=e?"ol":"ul",s=e&&n!==1?' start="'+n+'"':"";return"<"+r+s+`>
`+i+"</"+r+`>
`}listitem(t){return`<li>${this.parser.parse(t.tokens)}</li>
`}checkbox({checked:t}){return"<input "+(t?'checked="" ':"")+'disabled="" type="checkbox"> '}paragraph({tokens:t}){return`<p>${this.parser.parseInline(t)}</p>
`}table(t){let e="",n="";for(let r=0;r<t.header.length;r++)n+=this.tablecell(t.header[r]);e+=this.tablerow({text:n});let i="";for(let r=0;r<t.rows.length;r++){let s=t.rows[r];n="";for(let o=0;o<s.length;o++)n+=this.tablecell(s[o]);i+=this.tablerow({text:n})}return i&&(i=`<tbody>${i}</tbody>`),`<table>
<thead>
`+e+`</thead>
`+i+`</table>
`}tablerow({text:t}){return`<tr>
${t}</tr>
`}tablecell(t){let e=this.parser.parseInline(t.tokens),n=t.header?"th":"td";return(t.align?`<${n} align="${t.align}">`:`<${n}>`)+e+`</${n}>
`}strong({tokens:t}){return`<strong>${this.parser.parseInline(t)}</strong>`}em({tokens:t}){return`<em>${this.parser.parseInline(t)}</em>`}codespan({text:t}){return`<code>${me(t,!0)}</code>`}br(t){return"<br>"}del({tokens:t}){return`<del>${this.parser.parseInline(t)}</del>`}link({href:t,title:e,text:n,tokens:i,autolink:r}){let s=r?me(n,!0):this.parser.parseInline(i),o=lr(t);if(o===null)return s;t=me(o,r);let c='<a href="'+t+'"';return e&&(c+=' title="'+me(e)+'"'),c+=">"+s+"</a>",c}image({href:t,title:e,text:n,tokens:i}){i&&(n=this.parser.parseInline(Kn(i),this.parser.textRenderer));let r=lr(t);if(r===null)return me(n);t=r;let s=`<img src="${me(t)}" alt="${me(n)}"`;return e&&(s+=` title="${me(e)}"`),s+=">",s}text(t){return"tokens"in t&&t.tokens?this.parser.parseInline(t.tokens):"escaped"in t&&t.escaped?t.text:me(t.text)}},pi=class{constructor(){W(this,"parser")}strong({text:t,tokens:e}){return e?this.parser.parseInline(e,this):t}em({text:t,tokens:e}){return e?this.parser.parseInline(e,this):t}codespan({text:t}){return t}del({text:t,tokens:e}){return e?this.parser.parseInline(e,this):t}html({text:t}){return t}text({text:t}){return t}link({text:t,tokens:e}){return e?this.parser.parseInline(e,this):t}image({text:t,tokens:e}){return e?this.parser.parseInline(e,this):t}br(){return`
`}checkbox({raw:t}){return t}},Re=class Qn{constructor(e){W(this,"options");W(this,"renderer");W(this,"textRenderer");this.options=e||lt,this.options.renderer=this.options.renderer||new hn,this.renderer=this.options.renderer,this.renderer.options=this.options,this.renderer.parser=this,this.textRenderer=new pi,this.textRenderer.parser=this}static parse(e,n){return new Qn(n).parse(e)}static parseInline(e,n){return new Qn(n).parseInline(e)}parse(e){var i;this.renderer.parser=this;let n="";for(let r=0;r<e.length;r++){let s=e[r],o=(i=this.options.extensions)==null?void 0:i.renderers;if(o&&Object.hasOwn(o,s.type)&&o[s.type]){let p=s,g=o[p.type].call({parser:this},p);if(g!==!1||!["space","hr","heading","code","table","blockquote","list","checkbox","html","def","paragraph","text"].includes(p.type)){n+=g===!1?"":g??"";continue}}let c=s;switch(c.type){case"space":{n+=this.renderer.space(c);break}case"hr":{n+=this.renderer.hr(c);break}case"heading":{n+=this.renderer.heading(c);break}case"code":{n+=this.renderer.code(c);break}case"table":{n+=this.renderer.table(c);break}case"blockquote":{n+=this.renderer.blockquote(c);break}case"list":{n+=this.renderer.list(c);break}case"checkbox":{n+=this.renderer.checkbox(c);break}case"html":{n+=this.renderer.html(c);break}case"def":{n+=this.renderer.def(c);break}case"paragraph":{n+=this.renderer.paragraph(c);break}case"text":{n+=this.renderer.text(c);break}default:{let p='Token with "'+c.type+'" type was not found.';if(this.options.silent)return console.error(p),"";throw new Error(p)}}}return n}parseInline(e,n=this.renderer){var r;n.parser=this;let i="";for(let s=0;s<e.length;s++){let o=e[s],c=(r=this.options.extensions)==null?void 0:r.renderers;if(c&&Object.hasOwn(c,o.type)&&c[o.type]){let g=c[o.type].call({parser:this},o);if(g!==!1||!["escape","html","link","image","checkbox","strong","em","codespan","br","del","text"].includes(o.type)){i+=g===!1?"":g??"";continue}}let p=o;switch(p.type){case"escape":{i+=n.text(p);break}case"html":{i+=n.html(p);break}case"link":{i+=n.link(p);break}case"image":{i+=n.image(p);break}case"checkbox":{i+=n.checkbox(p);break}case"strong":{i+=n.strong(p);break}case"em":{i+=n.em(p);break}case"codespan":{i+=n.codespan(p);break}case"br":{i+=n.br(p);break}case"del":{i+=n.del(p);break}case"text":{i+=n.text(p);break}default:{let g='Token with "'+p.type+'" type was not found.';if(this.options.silent)return console.error(g),"";throw new Error(g)}}}return i}},ln,it=(ln=class{constructor(t){W(this,"options");W(this,"block");this.options=t||lt}preprocess(t){return t}postprocess(t){return t}processAllTokens(t){return t}emStrongMask(t){return t}provideLexer(t=this.block){return t?Ee.lex:Ee.lexInline}provideParser(t=this.block){return t?Re.parse:Re.parseInline}},W(ln,"passThroughHooks",new Set(["preprocess","postprocess","processAllTokens","emStrongMask"])),W(ln,"passThroughHooksRespectAsync",new Set(["preprocess","postprocess","processAllTokens"])),ln);function Ge(t,e){if(Array.isArray(e))for(let n=0;n<e.length;n++)t.push(e[n]);else t.push(e)}var To=class{constructor(...t){W(this,"defaults",ti());W(this,"options",this.setOptions);W(this,"parse",this.parseMarkdown(!0));W(this,"parseInline",this.parseMarkdown(!1));W(this,"Parser",Re);W(this,"Renderer",hn);W(this,"TextRenderer",pi);W(this,"Lexer",Ee);W(this,"Tokenizer",at);W(this,"Hooks",it);this.use(...t)}walkTokens(t,e){var i,r;let n=[];for(let s of t)switch(Ge(n,e.call(this,s)),s.type){case"table":{let o=s;for(let c of o.header)Ge(n,this.walkTokens(c.tokens,e));for(let c of o.rows)for(let p of c)Ge(n,this.walkTokens(p.tokens,e));break}case"list":{let o=s;Ge(n,this.walkTokens(o.items,e));break}default:{let o=s;(r=(i=this.defaults.extensions)==null?void 0:i.childTokens)!=null&&r[o.type]?this.defaults.extensions.childTokens[o.type].forEach(c=>{if(o[c]){let p=o[c].flat(1/0);Ge(n,this.walkTokens(p,e))}}):o.tokens&&Ge(n,this.walkTokens(o.tokens,e))}}return n}use(...t){let e=this.defaults.extensions||{renderers:Object.create(null),childTokens:Object.create(null)};return t.forEach(n=>{let i={...n};if(i.async=this.defaults.async||i.async||!1,n.extensions&&(n.extensions.forEach(r=>{if(!r.name)throw new Error("extension name required");if("renderer"in r&&r.renderer){let s=r.renderer,o=e.renderers[r.name];o?e.renderers[r.name]=function(...c){let p=s.apply(this,c);return p===!1&&(p=o.apply(this,c)),p}:e.renderers[r.name]=s}if("tokenizer"in r&&r.tokenizer){if(!r.level||r.level!=="block"&&r.level!=="inline")throw new Error("extension level must be 'block' or 'inline'");let s=e[r.level];s?s.unshift(r.tokenizer):e[r.level]=[r.tokenizer],r.start&&(r.level==="block"?e.startBlock?e.startBlock.push(r.start):e.startBlock=[r.start]:r.level==="inline"&&(e.startInline?e.startInline.push(r.start):e.startInline=[r.start]))}"childTokens"in r&&r.childTokens&&(e.childTokens[r.name]=r.childTokens)}),i.extensions=e),n.renderer){let r=this.defaults.renderer||new hn(this.defaults);for(let s in n.renderer){if(!(s in r))throw new Error(`renderer '${s}' does not exist`);if(["options","parser"].includes(s))continue;let o=s,c=n.renderer[o];if(c===void 0)continue;let p=r[o];r[o]=(...g)=>{let f=c.apply(r,g);return f===!1&&(f=p.apply(r,g)),f===!1?"":f??""}}i.renderer=r}if(n.tokenizer){let r=this.defaults.tokenizer||new at(this.defaults);for(let s in n.tokenizer){if(!(s in r))throw new Error(`tokenizer '${s}' does not exist`);if(["options","rules","lexer"].includes(s))continue;let o=s,c=n.tokenizer[o];if(c===void 0)continue;let p=r[o];r[o]=(...g)=>{let f=c.apply(r,g);return f===!1&&(f=p.apply(r,g)),f}}i.tokenizer=r}if(n.hooks){let r=this.defaults.hooks||new it;for(let s in n.hooks){if(!(s in r))throw new Error(`hook '${s}' does not exist`);if(["options","block"].includes(s))continue;let o=s,c=n.hooks[o];if(c===void 0)continue;let p=r[o];if(it.passThroughHooks.has(s)){let g=it.passThroughHooksRespectAsync.has(s);r[o]=function(f){var m,k;let d=(this&&typeof this=="object"?"options"in this&&this.options?this:"lexer"in this?(k=(m=this.lexer)==null?void 0:m.options)==null?void 0:k.hooks:void 0:void 0)??r;if(g&&d.options.async)return(async()=>{let T=await c.call(d,f);return p.call(d,T)})();let A=c.call(d,f);return p.call(d,A)}}else r[o]=function(...g){let f=this&&typeof this=="object"&&this.options?this:r;if(f.options.async)return(async()=>{let A=await c.apply(f,g);return A===!1&&(A=await p.apply(f,g)),A})();let d=c.apply(f,g);return d===!1&&(d=p.apply(f,g)),d}}i.hooks=r}if(n.walkTokens){let r=this.defaults.walkTokens,s=n.walkTokens;i.walkTokens=function(o){let c=[];return Ge(c,s.call(this,o)),r&&Ge(c,r.call(this,o)),c}}this.defaults={...this.defaults,...i}}),this}setOptions(t){return this.defaults={...this.defaults,...t},this}lexer(t,e){return Ee.lex(t,e??this.defaults)}parser(t,e){return Re.parse(t,e??this.defaults)}parseMarkdown(t){return(e,n)=>{let i={...n},r={...this.defaults,...i},s=this.onError(!!r.silent,!!r.async);if(this.defaults.async===!0&&i.async===!1)return s(new Error("marked(): The async option was set to true by an extension. Remove async: false from the parse options object to return a Promise."));if(typeof e>"u"||e===null)return s(new Error("marked(): input parameter is undefined or null"));if(typeof e!="string")return s(new Error("marked(): input parameter is of type "+Object.prototype.toString.call(e)+", string expected"));if(r.hooks&&((r.async||r.hooks!==this.defaults.hooks)&&Object.getPrototypeOf(r.hooks)===it.prototype&&(r.hooks=Object.assign(Object.create(it.prototype),r.hooks)),r.hooks.options=r,r.hooks.block=t),r.async)return(async()=>{let o=r.hooks?await r.hooks.preprocess(e):e,c=await(r.hooks?await r.hooks.provideLexer(t):t?Ee.lex:Ee.lexInline)(o,r),p=r.hooks?await r.hooks.processAllTokens(c):c;r.walkTokens&&await Promise.all(this.walkTokens(p,r.walkTokens));let g=await(r.hooks?await r.hooks.provideParser(t):t?Re.parse:Re.parseInline)(p,r);return r.hooks?await r.hooks.postprocess(g):g})().catch(s);try{r.hooks&&(e=r.hooks.preprocess(e));let o=(r.hooks?r.hooks.provideLexer(t):t?Ee.lex:Ee.lexInline)(e,r);r.hooks&&(o=r.hooks.processAllTokens(o)),r.walkTokens&&this.walkTokens(o,r.walkTokens);let c=(r.hooks?r.hooks.provideParser(t):t?Re.parse:Re.parseInline)(o,r);return r.hooks&&(c=r.hooks.postprocess(c)),c}catch(o){return s(o)}}}onError(t,e){return n=>{let i=n instanceof Error?n:new Error(String(n)),r=i.message+`
Please report this to https://github.com/markedjs/marked.`;if(t){let s="<p>An error occurred:</p><pre>"+me(r,!0)+"</pre>";return e?Promise.resolve(s):s}try{i.message=r}catch{}if(e)return Promise.reject(i);throw i}}},ot=new To;function G(t,e){return ot.parse(t,e)}function So(t,e){return ot.parseInline(t,e)}G.options=G.setOptions=function(t){return ot.setOptions(t),G.defaults=ot.defaults,Tr(G.defaults),G};G.getDefaults=ti;G.defaults=lt;function Ao(...t){return ot.use(...t),G.defaults=ot.defaults,Tr(G.defaults),G}G.use=Ao;G.walkTokens=function(t,e){return ot.walkTokens(t,e)};G.parseInline=So;G.Parser=Re;G.parser=Re.parse;G.Renderer=hn;G.TextRenderer=pi;G.Lexer=Ee;G.lexer=Ee.lex;G.Tokenizer=at;G.Hooks=it;G.parse=G;G.options;G.setOptions;G.walkTokens;G.parseInline;Re.parse;Ee.lex;G.setOptions({gfm:!0,breaks:!0});const Eo={ALLOWED_TAGS:["p","br","hr","strong","em","del","code","pre","blockquote","ul","ol","li","a","h1","h2","h3","h4","h5","h6","table","thead","tbody","tr","th","td","span"],ALLOWED_ATTR:["href","title","class","align"]};function Ro(t){return hs.sanitize(G.parse(t??""),Eo).replace(/<a /g,'<a target="_blank" rel="noreferrer noopener" ')}function jo(t,e){let n,i;return{async load({job:r,epoch:s}){n==null||n.abort(),n=new AbortController;const{signal:o}=n,c=await Ze.preview(t,r,s,o).catch(()=>null);o.aborted||(i&&URL.revokeObjectURL(i),i=c?URL.createObjectURL(c):"",e(i))},close(){n==null||n.abort(),i&&URL.revokeObjectURL(i),i=""}}}function Co(t){let e=!0,n=!1;const i=[];function r(){e||!i.length||(e=!0,t(i.shift()))}function s(c){if(n)return;c.kind==="finish"&&(n=!0);const p=i.at(-1);if(!(c.kind==="frame"&&(e||i.length))){if((p==null?void 0:p.kind)===c.kind&&p.origin===c.origin&&(c.kind==="move"&&i.pop(),c.kind==="scroll")){p.y+=c.y;return}i.push(c),r()}}function o(c,p=!1){for(p&&(n=!1),e=!1;i.length&&i[0].origin!==c&&!["finish","takeover"].includes(i[0].kind);)i.shift();return r(),!e&&!n}return{send:s,received:o}}function No({botId:t,frame:e}){const[n,i]=S.useState(null),[r]=S.useState(()=>jo(t,i));return S.useEffect(()=>r.close,[r]),S.useEffect(()=>{r.load(e)},[r,e]),n?l.jsx("img",{src:n,alt:"助手当前浏览的网页"}):l.jsx("p",{role:"status",children:n===null?"正在加载网页预览…":"暂时无法获取预览，请稍后重新打开。"})}function Lo({botId:t,mode:e,setMode:n}){const[i,r]=S.useState(""),[s,o]=S.useState(null),[c,p]=S.useState("正在启动浏览器…"),g=S.useRef(null),f=S.useRef(0),d=S.useRef(null),A=e==="agent";S.useEffect(()=>{if(!window.isSecureContext){p("请通过 HTTPS 或本机地址接管浏览器");return}const _=location.protocol==="https:"?"wss:":"ws:",b=new WebSocket(_+"//"+location.host+"/api/browser/control"),w=Co(P=>b.send(JSON.stringify(P)));let j="",L,D=!1;g.current=(P,M={})=>{D&&P!=="frame"&&P!=="takeover"||(clearTimeout(L),b.readyState===WebSocket.OPEN&&(w.send({kind:P,origin:j,...M}),P==="takeover"&&(D=!1,n("control"))))};function X(){clearTimeout(L),b.onopen=b.onmessage=b.onclose=null,b.close()}return b.onopen=()=>b.send(JSON.stringify({botId:t,token:Gn.token()})),b.onmessage=({data:P})=>{const M=JSON.parse(P);if(M.error){p(M.error),o(null),X();return}if(M.done){D=!0,n("agent"),w.received(j,!0),g.current("frame");return}o(M),p(M.warning||""),j=M.origin||"",clearTimeout(L),w.received(j)&&(M.image||D)&&(L=setTimeout(()=>g.current("frame"),750))},b.onclose=()=>{X(),o(null),p("连接已断开或超时，请关闭后重新接管")},X},[t,n]);const m=!!(s!=null&&s.image);S.useEffect(()=>{const _=d.current;if(!_||A)return;function b(w){w.preventDefault(),g.current("scroll",{y:Math.round(w.deltaY)})}return _.addEventListener("wheel",b,{passive:!1}),()=>_.removeEventListener("wheel",b)},[m,A]);function k(_,b){if(!_.isPrimary||_.button>0)return;const w=_.currentTarget;if(b==="down")w.setPointerCapture(_.pointerId),w.focus();else if(!w.hasPointerCapture(_.pointerId))return;if(b==="move"){if(_.timeStamp-f.current<100)return;f.current=_.timeStamp}const j=w.getBoundingClientRect();g.current(b,{x:Math.floor((_.clientX-j.left)*1080/j.width),y:Math.floor((_.clientY-j.top)*720/j.height)})}function T(_){if(_.ctrlKey||_.metaKey||_.nativeEvent.isComposing)return;const b=_.key;if(b.length===1)g.current("text",{text:b});else if(["Enter","Tab","Backspace","Delete","ArrowLeft","ArrowRight","ArrowDown","ArrowUp"].includes(b))g.current("key",{text:b});else return;_.preventDefault()}function v(_){_.preventDefault();const b=i.trim();b&&g.current("navigate",{text:/^https?:\/\//i.test(b)?b:"https://"+b})}return l.jsxs(l.Fragment,{children:[!A&&l.jsxs("form",{onSubmit:v,children:[m&&l.jsx(xe,{variant:"ghost","aria-label":"刷新网页",icon:l.jsx(ge,{name:"reload"}),onClick:()=>g.current("reload")}),l.jsx("input",{"aria-label":"网址",autoComplete:"off",placeholder:"输入网址，例如 x.com",value:i,onChange:_=>r(_.target.value),disabled:!s}),l.jsx(xe,{type:"submit",disabled:!s||!i.trim(),children:"打开"})]}),m?l.jsxs(l.Fragment,{children:[l.jsx("p",{children:s.origin}),l.jsx("img",{ref:d,src:"data:image/jpeg;base64,"+s.image,inert:A,tabIndex:0,alt:"Agent 浏览器交互画面",draggable:!1,onPointerDown:_=>k(_,"down"),onPointerMove:_=>k(_,"move"),onPointerUp:_=>k(_,"up"),onPointerCancel:_=>k(_,"up"),onKeyDown:T,onPaste:_=>{_.preventDefault(),g.current("text",{text:_.clipboardData.getData("text")})}})]}):l.jsx("p",{role:"status",children:c||(A?"等待 Agent 打开网页":"输入网址开始浏览")}),s&&l.jsxs("footer",{children:[l.jsx("span",{children:A?"已交还当前页。发消息让 Agent 继续操作，关闭侧栏会结束共享。":"各 Bot 共用网站登录态，其他标签页也可能保存更改。关闭侧栏不会撤销登录。"}),l.jsx(xe,{onClick:()=>g.current(A?"takeover":"finish"),children:A?"重新接管":"完成并交还"})]})]})}function Oo({botId:t,frame:e,mode:n,setMode:i}){return l.jsxs("aside",{id:"browser-panel",className:n,"aria-label":"浏览器",children:[l.jsxs("header",{children:[l.jsx(ge,{name:"browser"}),l.jsx("strong",{children:n==="preview"?"只读预览":n==="agent"?"Agent 操作":"手动接管"}),n==="preview"&&l.jsx(xe,{onClick:()=>i("control"),children:"接管浏览器"}),l.jsx(xe,{variant:"ghost","aria-label":"关闭浏览器侧栏",icon:l.jsx(ge,{name:"close"}),onClick:()=>i("")})]}),n==="preview"?l.jsx(No,{botId:t,frame:e},e.job+"/"+e.epoch):l.jsx(Lo,{botId:t,mode:n,setMode:i})]})}const Io=()=>{var t;return typeof window<"u"&&((t=window.matchMedia)==null?void 0:t.call(window,"(prefers-reduced-motion: reduce)").matches)};function on({id:t,children:e,className:n}){const i=S.useRef({id:t,node:e}),[r,s]=S.useState(t),[o,c]=S.useState(null);return r!==t&&(s(t),c(i.current)),i.current={id:t,node:e},S.useEffect(()=>{if(!o)return;const p=window.setTimeout(()=>c(null),300);return()=>window.clearTimeout(p)},[o]),l.jsxs("span",{className:["ui-mac__swap",n].filter(Boolean).join(" "),children:[o&&l.jsx("span",{className:"ui-mac__swap-item","data-out":"","aria-hidden":"true",children:o.node},`out-${o.id}`),l.jsx("span",{className:"ui-mac__swap-item",children:e},t)]})}const Be=({d:t,solid:e})=>l.jsx("svg",{viewBox:"0 0 16 16",className:"ui-mac__glyph","data-solid":e||void 0,"aria-hidden":"true",children:l.jsx("path",{d:t})}),Do=()=>l.jsxs("svg",{viewBox:"0 0 16 16",className:"ui-mac__glyph","aria-hidden":"true",children:[l.jsx("path",{className:"ui-mac__fill",d:"M7.4 3.2a.6.6 0 0 1 1 .46v8.68a.6.6 0 0 1-1 .46L4.6 10.5H3A1.5 1.5 0 0 1 1.5 9V7A1.5 1.5 0 0 1 3 5.5h1.6l2.8-2.3Z"}),l.jsx("path",{d:"M10.6 6.2a2.6 2.6 0 0 1 0 3.6M12.4 4.4a5.2 5.2 0 0 1 0 7.2"})]}),Ue={copy:"M5.5 2A1.5 1.5 0 0 0 4 3.5V4h5A3 3 0 0 1 12 7v5h.5a1.5 1.5 0 0 0 1.5-1.5v-7A1.5 1.5 0 0 0 12.5 2h-7ZM3.5 5A1.5 1.5 0 0 0 2 6.5v6A1.5 1.5 0 0 0 3.5 14H9a1.5 1.5 0 0 0 1.5-1.5v-6A1.5 1.5 0 0 0 9 5H3.5Z",check:"M1.5 8a6.5 6.5 0 1 1 13 0 6.5 6.5 0 0 1-13 0Zm8.9-1.2a.5.5 0 0 0-.8-.6L7.44 9.23 6.35 8.15a.5.5 0 1 0-.7.7l1.5 1.5a.5.5 0 0 0 .76-.06l2.5-3.5Z",tick:"M3.5 8.5 6.5 11.5 12.5 4.5",redo:"M13 8a5 5 0 1 1-1.46-3.54M13 2.5v2.5h-2.5",thumb:"M4.5 7v6.5H3a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1h1.5Zm1 6.5h5.95a1.5 1.5 0 0 0 1.47-1.2l.86-4.3A1.5 1.5 0 0 0 12.31 6.2H9.5l.42-2.08A1.4 1.4 0 0 0 7.3 3.1L5.5 6.8v6.7Z",next:"M10.85 7.65a.5.5 0 0 1 0 .7L7.2 12a.5.5 0 0 1-.7-.7L9.79 8 6.5 4.7a.5.5 0 1 1 .7-.7l3.65 3.65Z",close:"m4.5 4.5 7 7m0-7-7 7"},Jn=["copy","regenerate","feedback","speak"],Mo=t=>Array.isArray(t)?[...new Set(t)].filter(e=>Jn.includes(e)):Jn,Wn=(t,e)=>typeof t=="number"&&Number.isFinite(t)?Math.floor(t):e,bt=t=>t.toLocaleString("en-US"),Po=["Not accurate","Too long","Didn't follow instructions","Other"];function zo({text:t,actions:e=Jn,versions:n,version:i,defaultVersion:r,onVersionChange:s,onCopy:o,onRegenerate:c,regenerating:p=!1,onFeedback:g,reasons:f=Po,onSpeak:d,speaking:A,speakDuration:m,quiet:k=!0,label:T="Message actions",className:v}){const _=S.useId(),b=Mo(e),w=S.useRef(null);S.useEffect(()=>{const R=w.current,Z=k?R==null?void 0:R.closest("[data-ui-message]"):null;if(!R||!Z)return;let ct=!1;const Xe=()=>R.toggleAttribute("data-hot",ct||Z.contains(document.activeElement)),St=()=>(ct=!0,Xe()),ut=()=>(ct=!1,Xe()),ke=()=>requestAnimationFrame(Xe);return Z.addEventListener("pointerenter",St),Z.addEventListener("pointerleave",ut),Z.addEventListener("focusin",ke),Z.addEventListener("focusout",ke),()=>{Z.removeEventListener("pointerenter",St),Z.removeEventListener("pointerleave",ut),Z.removeEventListener("focusin",ke),Z.removeEventListener("focusout",ke),R.removeAttribute("data-hot")}},[k]);const j=Math.max(1,Wn(typeof n=="number"?n:Array.isArray(n)?n.length:1,1)),[L,D]=S.useState(()=>Math.min(j-1,Math.max(0,Wn(r,j-1)))),[X,P]=S.useState(j),[M,C]=S.useState(null),[Y,ae]=S.useState(!1),[$,oe]=S.useState(null),[he,be]=S.useState(""),[z,B]=S.useState(!1);X!==j&&(j>X&&(D(j-1),C(null),ae(!1)),P(j));const H=Math.min(j-1,Math.max(0,Wn(i,L))),_e=R=>{const Z=Math.min(j-1,Math.max(0,R));Z!==H&&(i===void 0&&D(Z),s==null||s(Z),U(`Version ${bt(Z+1)} of ${bt(j)}`))},[we,ye]=S.useState(""),U=R=>ye(Z=>Z===R?`${R} `:R),[ie,ce]=S.useState(0);S.useEffect(()=>{if(!ie)return;const R=window.setTimeout(()=>ce(0),1600);return()=>window.clearTimeout(R)},[ie]);const ve=()=>{var R;try{t!==void 0&&((R=navigator.clipboard)==null||R.writeText(t).catch(()=>{}))}catch{}o==null||o(t),ce(Date.now()),U("Copied")},[qe,mn]=S.useState(0),te=()=>{mn(R=>R+1),c==null||c(),U("Regenerating")},gn=()=>{if(M==="up"){C(null),g==null||g(null);return}C("up"),ae(!1),g==null||g("up"),U("Marked as good response")},xn=()=>{if(M==="down"){C(null),ae(!1),g==null||g(null);return}C("down"),ae(!0),B(!1),oe(null),be(""),g==null||g("down"),U("Marked as bad response. Tell us what went wrong below")},Ut=()=>{!$||z||(g==null||g("down",$==="Other"?he.trim()||"Other":$),B(!0),U("Thanks for the feedback"))};S.useEffect(()=>{if(!z)return;const R=window.setTimeout(()=>ae(!1),Io()?1200:1500);return()=>window.clearTimeout(R)},[z]);const Ft=S.useRef(null),qt=()=>{var R;ae(!1),(R=Ft.current)==null||R.focus()},[vt,Ht]=S.useState(!1),De=A??vt,Wt=t?t.trim().split(/\s+/).length:0,V=typeof m=="number"&&m>0?m:Math.max(2600,Wt*380);S.useEffect(()=>{if(A!==void 0||!vt)return;const R=window.setTimeout(()=>{Ht(!1),d==null||d(!1),U("Finished reading")},V);return()=>window.clearTimeout(R)},[vt,A,V]);const Tt=()=>{const R=!De;A===void 0&&Ht(R),d==null||d(R),U(R?"Reading aloud":"Stopped reading")},K=!!ie||Y||De||p,Me=R=>l.jsxs("span",{className:"ui-mac__item","data-flash":R.flash?"":void 0,children:[l.jsx("button",{ref:R.refEl,type:"button",className:`ui-mac__btn ui-mac__btn--${R.key}`,"aria-label":R.labelText,"aria-pressed":R.pressed,"aria-expanded":R.expanded,"aria-controls":R.controls,onClick:R.onClick,...R.extra,children:R.children}),l.jsx("span",{className:"ui-mac__tip","aria-hidden":"true",children:l.jsx(on,{id:R.tip,children:R.tip})})]},R.key),Te=b.map(R=>R==="copy"?Me({key:"copy",tip:ie?"Copied":"Copy",labelText:ie?"Copied":"Copy message",onClick:ve,flash:!!ie,extra:{"data-done":ie?"":void 0},children:l.jsxs("span",{className:"ui-mac__icon ui-mac__morph",children:[l.jsx("span",{className:"ui-mac__layer","data-on":ie?void 0:"",children:l.jsx(Be,{d:Ue.copy,solid:!0})}),l.jsx("span",{className:"ui-mac__layer ui-mac__layer--check","data-on":ie?"":void 0,children:l.jsx(Be,{d:Ue.check,solid:!0})})]})}):R==="regenerate"?l.jsxs("span",{className:"ui-mac__regen",children:[Me({key:"regenerate",tip:p?"Writing…":"Regenerate",labelText:"Regenerate response",onClick:te,extra:{"data-busy":p?"":void 0},children:l.jsx("span",{className:"ui-mac__icon",children:l.jsx("span",{className:"ui-mac__spin","data-spin":qe?"":void 0,children:l.jsx(Be,{d:Ue.redo})},qe)})}),l.jsx("span",{className:"ui-mac__versions","data-open":j>1?"":void 0,inert:j<2,children:l.jsxs("span",{className:"ui-mac__versions-clip",role:"group","aria-label":"Versions",children:[l.jsx("button",{type:"button",className:"ui-mac__step","data-dir":"prev","aria-label":"Previous version",disabled:H===0,onClick:()=>_e(H-1),children:l.jsx(Be,{d:Ue.next,solid:!0})}),l.jsxs("span",{className:"ui-mac__count","aria-label":`Version ${bt(H+1)} of ${bt(j)}`,children:[l.jsx(on,{id:String(H),className:"ui-mac__count-now",children:bt(H+1)}),l.jsx("span",{"aria-hidden":"true",children:"/"}),l.jsx(on,{id:String(j),children:bt(j)})]}),l.jsx("button",{type:"button",className:"ui-mac__step","data-dir":"next","aria-label":"Next version",disabled:H>=j-1,onClick:()=>_e(H+1),children:l.jsx(Be,{d:Ue.next,solid:!0})})]})})]},"regenerate"):R==="feedback"?l.jsxs(S.Fragment,{children:[Me({key:"up",tip:M==="up"?"Thanks!":"Good response",labelText:"Good response",pressed:M==="up",onClick:gn,children:l.jsx("span",{className:"ui-mac__icon ui-mac__thumb",children:l.jsx(Be,{d:Ue.thumb,solid:!0})})}),Me({key:"down",tip:"Bad response",labelText:"Bad response",pressed:M==="down",expanded:Y,controls:`${_}-feedback`,onClick:xn,refEl:Ft,children:l.jsx("span",{className:"ui-mac__icon ui-mac__thumb",children:l.jsx(Be,{d:Ue.thumb,solid:!0})})})]},"feedback"):Me({key:"speak",tip:De?"Stop":"Read aloud",labelText:De?"Stop reading":"Read aloud",pressed:De,onClick:Tt,children:l.jsxs("span",{className:"ui-mac__icon ui-mac__morph",children:[l.jsx("span",{className:"ui-mac__layer","data-on":De?void 0:"",children:l.jsx(Do,{})}),l.jsxs("span",{className:"ui-mac__layer ui-mac__eq","data-on":De?"":void 0,children:[l.jsx("i",{}),l.jsx("i",{}),l.jsx("i",{}),l.jsx("i",{})]})]})})),Ve=R=>{R.key==="Escape"&&(R.stopPropagation(),qt())};return l.jsxs("div",{ref:w,className:["ui-mac",v].filter(Boolean).join(" "),"data-quiet":k?"":void 0,"data-active":K?"":void 0,children:[l.jsx("style",{href:"ui-message-actions-clean",precedence:"default",children:$o}),l.jsx("div",{className:"ui-mac__bar",role:"group","aria-label":T,children:Te}),b.includes("feedback")&&l.jsx("div",{id:`${_}-feedback`,className:"ui-mac__fold","data-open":Y?"":void 0,inert:!Y,children:l.jsx("div",{className:"ui-mac__clip",children:l.jsxs("div",{className:"ui-mac__panel",role:"group","aria-labelledby":`${_}-ask`,onKeyDown:Ve,children:[l.jsxs("div",{className:"ui-mac__panel-head",children:[l.jsx("span",{id:`${_}-ask`,className:"ui-mac__ask",children:"What went wrong?"}),l.jsx("button",{type:"button",className:"ui-mac__close","aria-label":"Close feedback",onClick:qt,children:l.jsx(Be,{d:Ue.close})})]}),l.jsxs("div",{className:"ui-mac__chips",children:[(Array.isArray(f)?f:[]).map((R,Z)=>l.jsx("button",{type:"button",className:"ui-mac__chip","aria-pressed":$===R,disabled:z,onClick:()=>oe($===R?null:R),title:R,dir:"auto",children:R},`${R}-${Z}`)),l.jsx("button",{type:"button",className:"ui-mac__send","data-sent":z?"":void 0,disabled:!$,"aria-disabled":z||void 0,onClick:Ut,children:l.jsx(on,{id:z?"sent":"send",children:z?l.jsxs(l.Fragment,{children:[l.jsx(Be,{d:Ue.tick}),"Thanks!"]}):"Send"})})]}),Array.isArray(f)&&f.includes("Other")&&l.jsx("div",{className:"ui-mac__fold","data-open":$==="Other"&&!z?"":void 0,inert:$!=="Other"||z,children:l.jsx("div",{className:"ui-mac__clip",children:l.jsx("input",{className:"ui-mac__input",value:he,placeholder:"Tell us more (optional)",dir:"auto","aria-label":"What went wrong, in your words",onChange:R=>be(R.target.value),onKeyDown:R=>{R.key==="Enter"&&Ut()}})})})]})})}),l.jsx("span",{className:"ui-mac__sr","aria-live":"polite",children:we})]})}const $o=`
/* Colors and motion as variables – override them on .ui-mac */
.ui-mac {
  --ui-mac-card: var(--aui-surface, #ffffff);
  --ui-mac-strong: var(--aui-ink, #000000);
  --ui-mac-ink: var(--aui-ink, rgba(0, 0, 0, 0.88));
  --ui-mac-text: var(--aui-muted, rgba(0, 0, 0, 0.61));
  --ui-mac-muted: var(--aui-muted, rgba(0, 0, 0, 0.45));
  --ui-mac-faint: rgba(0, 0, 0, 0.27);
  --ui-mac-icon: var(--aui-muted, rgba(0, 0, 0, 0.447));
  --ui-mac-line: var(--aui-border, rgba(0, 0, 0, 0.06));
  --ui-mac-fill: rgba(0, 0, 0, 0.06);
  --ui-mac-wash: var(--aui-subtle, rgba(0, 0, 0, 0.03));
  --ui-mac-solid: var(--aui-primary, rgba(0, 0, 0, 0.88));
  --ui-mac-solid-hover: rgba(0, 0, 0, 0.8);
  --ui-mac-on-solid: var(--aui-on-primary, #fcfcfc);
  --ui-mac-accent: rgba(0, 96, 226, 0.765);
  --ui-mac-ok: var(--aui-success, #1e8a4f);
  --ui-mac-ok-bg: color-mix(in srgb, var(--aui-green, #5fc88a) 8%, transparent);
  /* Strokes are shadows: a 0.5px hairline plus a soft lift */
  --ui-mac-shadow: var(--aui-shadow-card, 0 0 0 0.5px rgba(0, 0, 0, 0.06), 0 1px 1px -1px rgba(0, 0, 0, 0.1), 0 1px 2px 0 rgba(0, 0, 0, 0.05));
  --ui-mac-shadow-pop: var(--aui-shadow-popover, 0 0 0 0.5px rgba(0, 0, 0, 0.08), 0 12px 28px -10px rgba(0, 0, 0, 0.16), 0 1px 2px 0 rgba(0, 0, 0, 0.05));
  --ui-mac-focus: var(--aui-focus, rgba(0, 96, 226, 0.7));
  --ui-mac-ease: var(--aui-ease, cubic-bezier(0.22, 1, 0.36, 1));
  box-sizing: border-box;
  display: block;
  width: 100%;
  min-width: 0;
  container-type: inline-size;
  font-family: var(--aui-font, "Inter", "InterVariable", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif);
  font-size: 13px;
  font-weight: 400;
  line-height: 20px;
  color: var(--ui-mac-ink);
  text-align: left;
  -webkit-font-smoothing: antialiased;
}
.ui-mac *, .ui-mac *::before, .ui-mac *::after { box-sizing: border-box; }
:where(.ui-mac) button { margin: 0; padding: 0; border: 0; background: none; font: inherit; color: inherit; text-align: inherit; cursor: pointer; -webkit-tap-highlight-color: transparent; }
.ui-mac button:focus-visible { outline: 2px solid var(--ui-mac-focus); outline-offset: 2px; }
/* Typing in a field: no ring – the caret shows where you are, the edge only firms up a little */
.ui-mac .ui-mac__input:is(:focus, :focus-visible) { outline: none; box-shadow: var(--ui-mac-shadow), inset 0 0 0 0.5px var(--aui-border-strong, var(--ui-mac-faint)); }
.ui-mac svg { display: block; flex: none; }
.ui-mac__sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }

/* ----- The bar: quiet until the message is hovered, something inside is focused or busy ----- */
/* Wraps to a second row in a very narrow message instead of running out of it */
.ui-mac__bar { display: flex; flex-wrap: wrap; align-items: center; gap: 2px; min-height: 28px; transition: opacity 240ms ease; }
.ui-mac[data-quiet] .ui-mac__bar { opacity: 0.6; }
.ui-mac[data-quiet]:hover .ui-mac__bar,
.ui-mac[data-quiet]:focus-within .ui-mac__bar,
.ui-mac[data-quiet][data-active] .ui-mac__bar,
.ui-mac[data-quiet][data-hot] .ui-mac__bar { opacity: 1; }

/* Ghost icon buttons; pressed takes the selected-tab look */
.ui-mac__item { position: relative; display: inline-flex; flex: none; }
.ui-mac__btn { display: grid; place-items: center; width: 28px; height: 28px; border-radius: calc(var(--aui-radius-sm, 5px) + 1px); color: var(--ui-mac-icon); transition: background-color 160ms ease, color 160ms ease, box-shadow 160ms ease; }
.ui-mac__btn:hover { background: var(--ui-mac-wash); color: var(--ui-mac-ink); }
.ui-mac__btn:active .ui-mac__icon { transform: scale(0.9); }
.ui-mac__btn[aria-pressed="true"],
.ui-mac__btn[aria-pressed="true"]:hover { background: var(--ui-mac-fill); box-shadow: inset 0 0 0 0.5px var(--ui-mac-line); color: var(--ui-mac-ink); }
.ui-mac__btn--copy[data-done] { color: var(--ui-mac-ok); }

.ui-mac__icon { position: relative; display: grid; place-items: center; width: 16px; height: 16px; transition: transform 160ms var(--ui-mac-ease); }
.ui-mac__glyph { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.1; stroke-linecap: round; stroke-linejoin: round; }
.ui-mac__glyph[data-solid] { fill: currentColor; stroke: none; }
.ui-mac__fill { fill: currentColor; stroke: none; }

/* Two icons on top of each other – one blurs away while the other comes in */
.ui-mac__morph { display: grid; }
.ui-mac__layer { grid-area: 1 / 1; display: grid; place-items: center; opacity: 0; transform: scale(0.6); filter: blur(2px); transition: opacity 200ms ease, transform 300ms var(--ui-mac-ease), filter 200ms ease; }
.ui-mac__layer[data-on] { opacity: 1; transform: none; filter: none; }

/* Regenerate spins once per press, and keeps going while busy */
.ui-mac__spin { display: grid; place-items: center; }
.ui-mac__spin[data-spin] { animation: ui-mac-spin 640ms var(--ui-mac-ease); }
.ui-mac__btn[data-busy] { color: var(--ui-mac-ink); }
.ui-mac__btn[data-busy] .ui-mac__spin { animation: ui-mac-spin 900ms linear infinite; }

/* Thumbs: down is the same glyph turned upside down; a vote gives it a little pop */
.ui-mac__btn--down .ui-mac__glyph { transform: scaleY(-1); }
.ui-mac__btn[aria-pressed="true"] .ui-mac__thumb { animation: ui-mac-pop 420ms var(--ui-mac-ease); }

/* Read aloud: four bars in the accent blue that bounce while it plays */
.ui-mac__eq { display: flex; align-items: center; justify-content: center; gap: 2px; width: 16px; height: 16px; color: var(--ui-mac-accent); }
.ui-mac__eq i { display: block; width: 2px; height: 11px; border-radius: 1px; background: currentColor; transform: scaleY(0.3); }
.ui-mac__eq[data-on] i { animation: ui-mac-eq 900ms ease-in-out infinite; }
.ui-mac__eq[data-on] i:nth-child(2) { animation-delay: -300ms; animation-duration: 760ms; }
.ui-mac__eq[data-on] i:nth-child(3) { animation-delay: -520ms; animation-duration: 1000ms; }
.ui-mac__eq[data-on] i:nth-child(4) { animation-delay: -140ms; animation-duration: 820ms; }

/* ----- Tooltips: a small white popover above the button – on hover after a beat, on keyboard focus, and briefly after Copy ----- */
.ui-mac__tip { position: absolute; bottom: calc(100% + 6px); left: 50%; z-index: 3; display: block; width: max-content; padding: 2px 8px; border-radius: 6px; background: var(--aui-overlay, var(--ui-mac-card)); box-shadow: var(--ui-mac-shadow-pop); font-size: 12px; font-weight: 500; line-height: 20px; color: var(--ui-mac-ink); white-space: nowrap; pointer-events: none; opacity: 0; transform: translate(-50%, 3px); transition: opacity 140ms ease, transform 200ms var(--ui-mac-ease); }
.ui-mac__btn:focus-visible + .ui-mac__tip,
.ui-mac__item[data-flash] .ui-mac__tip { opacity: 1; transform: translate(-50%, 0); transition-delay: 0ms; }
@media (hover: hover) {
  .ui-mac__item:hover .ui-mac__tip { opacity: 1; transform: translate(-50%, 0); transition-delay: 380ms; }
}

/* ----- Version switcher: unfolds next to Regenerate once there are two versions ----- */
.ui-mac__regen { display: inline-flex; align-items: center; flex: none; }
.ui-mac__versions { display: grid; grid-template-columns: 0fr; opacity: 0; transition: grid-template-columns 420ms var(--ui-mac-ease), opacity 220ms ease; }
.ui-mac__versions[data-open] { grid-template-columns: 1fr; opacity: 1; transition: grid-template-columns 420ms var(--ui-mac-ease), opacity 320ms ease 100ms; }
.ui-mac__versions-clip { display: flex; align-items: center; min-width: 0; overflow: hidden; padding-right: 2px; }
.ui-mac__step { display: grid; flex: none; place-items: center; width: 20px; height: 28px; border-radius: calc(var(--aui-radius-sm, 5px) + 1px); color: var(--ui-mac-icon); transition: background-color 160ms ease, color 160ms ease, opacity 160ms ease; }
.ui-mac__step[data-dir="prev"] .ui-mac__glyph { transform: scaleX(-1); }
.ui-mac__step:hover:not(:disabled) { background: var(--ui-mac-wash); color: var(--ui-mac-ink); }
.ui-mac__step:disabled { cursor: default; opacity: 0.45; }
.ui-mac__count { display: inline-flex; align-items: center; gap: 2px; padding: 0 2px; font-size: 12px; line-height: 16px; color: var(--aui-placeholder, var(--ui-mac-faint)); white-space: nowrap; font-variant-numeric: tabular-nums; }
.ui-mac__count-now { color: var(--ui-mac-ink); font-weight: 500; }
.ui-mac__count > .ui-mac__swap:last-child { color: var(--ui-mac-muted); }

/* ----- Swapping text ----- */
.ui-mac__swap { display: inline-grid; min-width: 0; }
.ui-mac__swap-item { grid-area: 1 / 1; display: inline-flex; align-items: center; justify-content: center; gap: 4px; min-width: 0; animation: ui-mac-in 300ms ease backwards; }
.ui-mac__swap-item[data-out] { animation: ui-mac-out 220ms ease both; }

/* ----- Feedback row: unfolds below the bar, no card of its own – it sits in the card the bar sits in ----- */
.ui-mac__fold { display: grid; grid-template-rows: 0fr; opacity: 0; transition: grid-template-rows 420ms var(--ui-mac-ease), opacity 220ms ease; }
.ui-mac__fold[data-open] { grid-template-rows: 1fr; opacity: 1; transition: grid-template-rows 420ms var(--ui-mac-ease), opacity 320ms ease 80ms; }
.ui-mac__clip { min-height: 0; overflow: hidden; margin: -3px; padding: 3px; }  /* the 3px keep hairlines and focus rings from being clipped */
.ui-mac__panel { padding: 10px 8px 8px; }
.ui-mac__panel-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 24px; }
.ui-mac__ask { font-size: 13px; font-weight: 500; line-height: 20px; color: var(--ui-mac-strong); }
.ui-mac__close { display: grid; flex: none; place-items: center; width: 24px; height: 24px; margin-right: -4px; border-radius: calc(var(--aui-radius-sm, 5px) + 1px); color: var(--ui-mac-icon); transition: background-color 160ms ease, color 160ms ease; }
.ui-mac__close:hover { background: var(--ui-mac-wash); color: var(--ui-mac-ink); }
.ui-mac__chips { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 8px; }
/* Reasons: the tab-button look – a hairline, gray text; the picked one gets the gray fill */
.ui-mac__chip { max-width: 100%; overflow: hidden; text-overflow: ellipsis; height: 28px; padding: 4px 10px; border-radius: calc(var(--aui-radius-sm, 5px) + 1px); box-shadow: inset 0 0 0 0.5px var(--ui-mac-line); font-size: 13px; font-weight: 500; line-height: 20px; color: var(--ui-mac-text); white-space: nowrap; transition: background-color 140ms ease, color 140ms ease, opacity 200ms ease; }
.ui-mac__chip:hover:not(:disabled) { background: var(--ui-mac-wash); color: var(--ui-mac-ink); }
.ui-mac__chip[aria-pressed="true"], .ui-mac__chip[aria-pressed="true"]:hover:not(:disabled) { background: var(--ui-mac-fill); color: var(--ui-mac-ink); }
.ui-mac__chip:disabled { cursor: default; }
.ui-mac__chip:disabled:not([aria-pressed="true"]) { opacity: 0.45; }
/* Send: the dark chip; once sent a soft green fill */
.ui-mac__send { display: inline-flex; align-items: center; justify-content: center; min-width: 60px; height: 28px; margin-left: auto; padding: 0 10px; border-radius: calc(var(--aui-radius-sm, 5px) + 1px); background: var(--ui-mac-solid); font-size: 13px; font-weight: 500; line-height: 20px; color: var(--ui-mac-on-solid); white-space: nowrap; transition: background-color 220ms ease, color 220ms ease, opacity 200ms ease; }
.ui-mac__send:hover:not(:disabled):not([data-sent]) { background: var(--ui-mac-solid-hover); }
.ui-mac__send:disabled { cursor: default; opacity: 0.3; }
.ui-mac__send[data-sent] { cursor: default; background: var(--ui-mac-ok-bg); color: var(--ui-mac-ok); }
.ui-mac__send .ui-mac__glyph { width: 14px; height: 14px; stroke-width: 1.5; }
.ui-mac__input { display: block; width: 100%; height: 32px; margin-top: 8px; padding: 0 10px; border: 0; border-radius: calc(var(--aui-radius, 7px) - 1px); background: var(--ui-mac-card); box-shadow: var(--ui-mac-shadow); font: inherit; font-size: 13px; line-height: 20px; color: var(--ui-mac-ink); outline: none; }
.ui-mac__input::placeholder { color: var(--aui-placeholder, var(--ui-mac-faint)); }

/* ----- Message text that crossfades between versions (MessageText) ----- */
.ui-mac-text { overflow: hidden; transition: height 360ms var(--ui-mac-ease, var(--aui-ease, cubic-bezier(0.22, 1, 0.36, 1))); }
.ui-mac-text__swap { display: grid; }
.ui-mac-text__inner { min-width: 0; overflow-wrap: anywhere; }
.ui-mac-text__swap > .ui-mac__swap-item { display: block; animation: ui-mac-text-in 420ms ease backwards; }
.ui-mac-text__swap > .ui-mac__swap-item[data-out] { animation: ui-mac-out 260ms ease both; }

@keyframes ui-mac-in { from { opacity: 0; filter: blur(2px); } }
@keyframes ui-mac-text-in { from { opacity: 0; filter: blur(3px); } }
@keyframes ui-mac-out { from { opacity: 1; } to { opacity: 0; filter: blur(2px); } }
@keyframes ui-mac-spin { from { transform: rotate(0deg); } to { transform: rotate(360deg); } }
@keyframes ui-mac-pop { 0% { transform: scale(1); } 40% { transform: scale(1.22) rotate(-8deg); } 100% { transform: scale(1); } }
@keyframes ui-mac-eq { 0%, 100% { transform: scaleY(0.3); } 50% { transform: scaleY(1); } }

/* Narrow: the feedback row stacks its send button under the reasons */
@container (max-width: 320px) {
  .ui-mac__send { flex-basis: 100%; }
}

@media (pointer: coarse) {
  .ui-mac[data-quiet] .ui-mac__bar { opacity: 1; }
  .ui-mac__btn { width: 36px; height: 36px; }
  .ui-mac__step { width: 28px; height: 36px; }
  .ui-mac__chip, .ui-mac__send { height: 34px; padding-top: 7px; padding-bottom: 7px; }
  .ui-mac__close { width: 32px; height: 32px; }
  .ui-mac__input { height: 38px; }
}

@media (prefers-reduced-motion: reduce) {
  .ui-mac *, .ui-mac *::before, .ui-mac *::after, .ui-mac-text, .ui-mac-text * { animation: none !important; transition: none !important; }
  .ui-mac__eq[data-on] i:nth-child(odd) { transform: scaleY(0.8); }
  .ui-mac__eq[data-on] i:nth-child(even) { transform: scaleY(0.5); }
}

/* Dark mode: follows a .dark class or data-theme="dark" on any ancestor, e.g. <html> */
:where(.dark, [data-theme="dark"]) .ui-mac {
  --ui-mac-card: var(--aui-surface, #1c1c1e);
  --ui-mac-strong: var(--aui-ink, #ffffff);
  --ui-mac-ink: var(--aui-ink, rgba(255, 255, 255, 0.9));
  --ui-mac-text: var(--aui-muted, rgba(255, 255, 255, 0.62));
  --ui-mac-muted: var(--aui-muted, rgba(255, 255, 255, 0.46));
  --ui-mac-faint: rgba(255, 255, 255, 0.3);
  --ui-mac-icon: var(--aui-muted, rgba(255, 255, 255, 0.5));
  --ui-mac-line: var(--aui-border, rgba(255, 255, 255, 0.08));
  --ui-mac-fill: rgba(255, 255, 255, 0.08);
  --ui-mac-wash: var(--aui-subtle, rgba(255, 255, 255, 0.04));
  --ui-mac-solid: var(--aui-primary, rgba(255, 255, 255, 0.9));
  --ui-mac-solid-hover: rgba(255, 255, 255, 0.8);
  --ui-mac-on-solid: var(--aui-on-primary, #1c1c1e);
  --ui-mac-accent: var(--aui-blue, #4fb0fe);
  --ui-mac-ok: var(--aui-green, #5fc88a);
  --ui-mac-ok-bg: color-mix(in srgb, var(--aui-green, #7dcf9f) 14%, transparent);
  --ui-mac-shadow: var(--aui-shadow-card, 0 0 0 0.5px rgba(255, 255, 255, 0.1), 0 1px 2px 0 rgba(0, 0, 0, 0.4));
  --ui-mac-shadow-pop: var(--aui-shadow-popover, 0 0 0 0.5px rgba(255, 255, 255, 0.12), 0 12px 28px -10px rgba(0, 0, 0, 0.6));
  --ui-mac-focus: var(--aui-focus, rgba(77, 141, 255, 0.8));
}
`,mr=["Thinking","Searching the web","Reading sources","Writing response"],Bo=Array.from({length:8},(t,e)=>e),Uo=t=>{if(t<60)return`${t}s`;const e=Math.floor(t/60);if(e<60)return`${e}m ${t%60}s`;const n=Math.floor(e/60);return n<24?`${n}h ${String(e%60).padStart(2,"0")}m`:`${Math.floor(n/24)}d ${n%24}h`};function Fo({phases:t=mr,interval:e=2200,phase:n,loop:i=!1,done:r=!1,doneLabel:s=g=>`Thought for ${Uo(g)}`,size:o="md",variant:c="pill",className:p}){const g=Array.isArray(t)?t.map(z=>String(z??"")):[],f=g.length?g:mr.slice(0,1),d=Number.isFinite(e)&&e>0?Math.max(e,200):2200,[A,m]=S.useState(0),[k,T]=S.useState(()=>Date.now()),[v,_]=S.useState(null),b=v??Math.max(1,Math.round((Date.now()-k)/1e3));r&&v===null&&_(b),!r&&v!==null&&(_(null),T(Date.now()),m(0)),S.useEffect(()=>{if(r||n!==void 0&&Number.isFinite(n)||f.length<2)return;const z=window.setInterval(()=>{m(B=>B+1<f.length?B+1:i?0:B)},d);return()=>window.clearInterval(z)},[r,n,f.length,d,i]);const w=n!==void 0&&Number.isFinite(n)?Math.floor(n):A,j=Math.min(Math.max(w,0),Math.max(f.length-1,0)),L=String((r?typeof s=="function"?s(b):s:f[j])??""),[D,X]=S.useState({key:0,text:L}),[P,M]=S.useState(null);L!==D.text&&(M(D),X({key:D.key+1,text:L}));const C=S.useRef(null),Y=S.useRef(null),ae=S.useRef(null),$=S.useRef(!1),he=S.useRef(r).current&&r&&D.key===0,be=S.useRef(()=>{});return be.current=()=>{const z=C.current,B=Y.current,H=ae.current;if(!z||!B||!H)return;const _e=H.scrollWidth+1,we=z.parentElement,ye={width:B.style.width,transition:B.style.transition};B.style.transition="none",B.style.width=`${_e}px`;const U=we?getComputedStyle(we):null,ie=we&&U?we.clientWidth-parseFloat(U.paddingLeft)-parseFloat(U.paddingRight):0,ce=we?Math.floor(ie-(z.offsetWidth-B.offsetWidth)):_e;B.style.width=ye.width,B.getBoundingClientRect(),B.style.transition=ye.transition;const ve=ce>0&&_e>ce;z.toggleAttribute("data-cut",ve),B.style.width=`${ve?ce:_e}px`},S.useLayoutEffect(()=>{const z=Y.current;!z||he||($.current||(z.style.transition="none"),be.current(),$.current||(z.getBoundingClientRect(),z.style.transition="",$.current=!0))},[D.key,he]),S.useEffect(()=>{var H;const z=(H=C.current)==null?void 0:H.parentElement;if(he||!z||typeof ResizeObserver>"u")return;const B=new ResizeObserver(()=>be.current());return B.observe(z),()=>B.disconnect()},[he]),l.jsxs("span",{ref:C,className:["ui-tlc",p].filter(Boolean).join(" "),"data-size":o,"data-variant":c,"data-done":r||void 0,"data-still":he||void 0,role:"status","aria-live":"polite",children:[l.jsx("style",{href:"ui-thinking-loader-clean",precedence:"default",children:qo}),l.jsxs("span",{className:"ui-tlc__icon","aria-hidden":"true",children:[l.jsx("svg",{className:"ui-tlc__spinner",viewBox:"0 0 16 16",children:Bo.map(z=>l.jsx("line",{x1:"8",y1:"1.75",x2:"8",y2:"4.75",transform:`rotate(${z*45} 8 8)`,style:{animationDelay:`${(z-8)*100}ms`}},z))}),l.jsx("svg",{className:"ui-tlc__check",viewBox:"0 0 16 16",children:l.jsx("path",{d:"M3.5 8.4 6.6 11.3 12.5 4.9",pathLength:1})})]}),l.jsxs("span",{ref:Y,className:"ui-tlc__text",children:[P&&l.jsx("span",{className:"ui-tlc__label ui-tlc__label--out","aria-hidden":"true",dir:"auto",onAnimationEnd:()=>M(null),children:P.text},P.key),l.jsx("span",{ref:ae,className:["ui-tlc__label",D.key>0&&"ui-tlc__label--in",!r&&"ui-tlc__shine"].filter(Boolean).join(" "),"data-text":D.text,title:D.text,dir:"auto",children:D.text},D.key)]})]})}const qo=`
.ui-tlc {
  --ui-tlc-ink: var(--aui-ink, rgba(0, 0, 0, 0.88));
  --ui-tlc-text: var(--aui-muted, rgba(0, 0, 0, 0.61));
  --ui-tlc-accent: rgba(0, 96, 226, 0.765);
  --ui-tlc-bg: var(--aui-surface, #ffffff);
  --ui-tlc-shadow: var(--aui-shadow-card, 0 0 0 0.5px rgba(0, 0, 0, 0.06), 0 1px 1px -1px rgba(0, 0, 0, 0.1), 0 1px 2px 0 rgba(0, 0, 0, 0.05));
  --ui-tlc-shine: rgba(255, 255, 255, 0.82);
  --ui-tlc-ease: var(--aui-ease, cubic-bezier(0.22, 1, 0.36, 1));
  --ui-tlc-h: 32px;
  --ui-tlc-font: 13px;
  --ui-tlc-lh: 20px;
  --ui-tlc-icon: 16px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  box-sizing: border-box;
  height: var(--ui-tlc-h);
  padding: 0 10px 0 8px;
  border-radius: calc(var(--aui-radius, 7px) + 1px);
  background: var(--ui-tlc-bg);
  box-shadow: var(--ui-tlc-shadow);
  color: var(--ui-tlc-text);
  font-family: var(--aui-font, "Inter", "InterVariable", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif);
  font-size: var(--ui-tlc-font);
  font-weight: 500;
  line-height: var(--ui-tlc-lh);
  letter-spacing: -0.003em;
  max-width: 100%;
  vertical-align: middle;
  -webkit-font-smoothing: antialiased;
}
.ui-tlc[data-size="sm"] {
  --ui-tlc-h: 26px;
  --ui-tlc-font: 12px;
  --ui-tlc-lh: 16px;
  --ui-tlc-icon: 14px;
  gap: 5px;
  padding: 0 8px 0 6px;
  border-radius: calc(var(--aui-radius, 7px) - 1px);
}
.ui-tlc[data-variant="plain"] {
  height: auto;
  padding: 0;
  background: none;
  box-shadow: none;
}

/* Spinner and check share one square and swap with a little scale */
.ui-tlc__icon {
  position: relative;
  flex: none;
  width: var(--ui-tlc-icon);
  height: var(--ui-tlc-icon);
}
.ui-tlc__icon svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
  transition: opacity 240ms ease, transform 420ms var(--ui-tlc-ease);
}
/* Thin rays in the accent blue – they fade one after another, so the spinner turns without rotating */
.ui-tlc__spinner line {
  stroke: var(--ui-tlc-accent);
  stroke-width: 1.1;
  stroke-linecap: round;
  opacity: 0.2;
  animation: ui-tlc-ray 800ms linear infinite;
}
.ui-tlc__check {
  opacity: 0;
  transform: scale(0.6);
  fill: none;
  stroke: var(--ui-tlc-accent);
  stroke-width: 1.2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.ui-tlc__check path {
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
}
.ui-tlc[data-done] .ui-tlc__spinner {
  opacity: 0;
  transform: scale(0.6) rotate(-45deg);
}
.ui-tlc[data-done] .ui-tlc__check {
  opacity: 1;
  transform: none;
}
.ui-tlc[data-done] .ui-tlc__check path {
  animation: ui-tlc-draw 360ms var(--ui-tlc-ease) 120ms forwards;
}

/* The text box glides to the width of the incoming label; labels roll through it */
/* min-width 0: in a narrow container the box gives way and the label ends in "…" */
.ui-tlc__text {
  position: relative;
  display: block;
  min-width: 0;
  height: var(--ui-tlc-lh);
  overflow: hidden;
  transition: width 460ms var(--ui-tlc-ease);
}
.ui-tlc__label {
  position: absolute;
  top: 0;
  left: 0;
  line-height: var(--ui-tlc-lh);
  white-space: nowrap;
}
/* Finished from the start: the label sits in the flow and CSS cuts it with "…" – no measuring */
.ui-tlc[data-still] .ui-tlc__text {
  width: auto;
  transition: none;
}
.ui-tlc[data-still] .ui-tlc__label {
  position: static;
  display: block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ui-tlc[data-cut] .ui-tlc__label {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ui-tlc[data-done] .ui-tlc__label {
  color: var(--ui-tlc-ink);
}
.ui-tlc__label--in {
  animation: ui-tlc-in 460ms var(--ui-tlc-ease) both;
}
.ui-tlc__label--out {
  animation: ui-tlc-out 320ms var(--ui-tlc-ease) both;
}

/* A darker band sweeping through the gray label while it works */
.ui-tlc__shine::after {
  content: attr(data-text);
  content: attr(data-text) / "";
  position: absolute;
  inset: 0;
  white-space: nowrap;
  color: transparent;
  background: linear-gradient(90deg, transparent 38%, var(--ui-tlc-shine) 50%, transparent 62%) 100% 0 / 300% 100% no-repeat;
  -webkit-background-clip: text;
  background-clip: text;
  animation: ui-tlc-sweep 1.6s linear infinite;
  pointer-events: none;
}

@keyframes ui-tlc-ray {
  0% { opacity: 1; }
  100% { opacity: 0.2; }
}
@keyframes ui-tlc-in {
  from { opacity: 0; transform: translateY(70%); filter: blur(3px); }
  to { opacity: 1; transform: none; filter: none; }
}
@keyframes ui-tlc-out {
  from { opacity: 1; transform: none; filter: none; }
  to { opacity: 0; transform: translateY(-70%); filter: blur(3px); }
}
@keyframes ui-tlc-draw {
  to { stroke-dashoffset: 0; }
}
@keyframes ui-tlc-sweep {
  from { background-position: 100% 0; }
  to { background-position: 0% 0; }
}

@media (prefers-reduced-motion: reduce) {
  .ui-tlc *,
  .ui-tlc *::after {
    animation-duration: 1ms !important;
    animation-delay: 0ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 1ms !important;
  }
  .ui-tlc__spinner line { opacity: 0.6; }
  .ui-tlc__shine::after { display: none; }
  .ui-tlc__check path { stroke-dashoffset: 0; }
}

/* Dark mode: follows a .dark class or data-theme="dark" on any ancestor, e.g. <html> */
:where(.dark, [data-theme="dark"]) .ui-tlc {
  --ui-tlc-ink: var(--aui-ink, rgba(255, 255, 255, 0.9));
  --ui-tlc-text: var(--aui-muted, rgba(255, 255, 255, 0.62));
  --ui-tlc-accent: var(--aui-blue, #4fb0fe);
  --ui-tlc-bg: var(--aui-surface, #1c1c1e);
  --ui-tlc-shadow: var(--aui-shadow-card, 0 0 0 0.5px rgba(255, 255, 255, 0.1), 0 1px 2px rgba(0, 0, 0, 0.4));
  --ui-tlc-shine: #ffffff;
}
`;function Ho({name:t,summary:e,icon:n,status:i,args:r,result:s,error:o,startedAt:c,duration:p,defaultOpen:g=!1,open:f,onOpenChange:d,openOnError:A=!0,onRetry:m,maxCodeHeight:k=220,className:T}){const v=S.useId(),[_,b]=S.useState(g),w=f??_,j=ae=>{f===void 0&&b(ae),d==null||d(ae)},[L,D]=S.useState(i),[X,P]=S.useState(!1);i!==L&&(D(i),f===void 0&&A&&(i==="error"&&!_?(b(!0),P(!0)):L==="error"&&X&&(b(!1),P(!1))));const M=Vo(i==="running",c,!1),C=i==="running"?M??0:p??M,Y=i==="running"?`${t} running`:i==="success"?`${t} finished`:`${t} failed${o?`: ${o}`:""}`;return l.jsxs("div",{className:["ui-tclc",T].filter(Boolean).join(" "),"data-status":i,"data-open":w||void 0,children:[l.jsx("style",{href:"ui-tool-call-clean",precedence:"default",children:tl}),l.jsx("span",{className:"ui-tclc-sr",role:"status","aria-live":"polite",children:Y}),l.jsxs("button",{type:"button",className:"ui-tclc__head","aria-expanded":w,"aria-controls":`${v}-body`,onClick:()=>{P(!1),j(!w)},children:[l.jsx("span",{className:"ui-tclc__icon","aria-hidden":"true",children:n??l.jsx(Yo,{})}),l.jsxs("span",{className:"ui-tclc__main",children:[l.jsx("code",{className:"ui-tclc__name",title:t,children:t}),e!=null&&l.jsx("span",{className:"ui-tclc__summary",dir:"auto",title:typeof e=="string"?e:void 0,children:e})]}),l.jsxs("span",{className:"ui-tclc__status",children:[i==="running"&&l.jsx(Go,{}),i==="success"&&l.jsxs("svg",{className:"ui-tclc__ok",viewBox:"0 0 16 16","aria-hidden":"true",children:[l.jsx("circle",{cx:"8",cy:"8",r:"7"}),l.jsx("path",{d:"M5.1 8.2 7.1 10.1 10.9 6",pathLength:1})]}),i==="error"&&l.jsx(br,{}),l.jsx("span",{className:"ui-tclc__time",children:i==="error"?"Failed":C!=null?Xo(C,i==="running"):null})]},i),l.jsx(Zo,{})]}),l.jsx("div",{className:"ui-tclc__body",id:`${v}-body`,inert:!w,children:l.jsx("div",{className:"ui-tclc__clip",children:l.jsxs("div",{className:"ui-tclc__sections",children:[i==="error"&&l.jsxs("div",{className:"ui-tclc__error",children:[l.jsx(br,{}),l.jsx("p",{className:"ui-tclc__error-text",dir:"auto",children:o??"The tool call failed."}),m&&l.jsxs("button",{type:"button",className:"ui-tclc__retry",onClick:m,children:[l.jsxs("svg",{viewBox:"0 0 16 16","aria-hidden":"true",children:[l.jsx("path",{d:"M2.75 8a5.25 5.25 0 1 0 1.6-3.77"}),l.jsx("path",{d:"M2.5 2.5v2.75h2.75"})]}),"Retry"]})]}),r!==void 0&&l.jsx(xr,{label:"Arguments",value:r,cap:k}),s!==void 0?l.jsx(xr,{label:"Result",value:s,cap:k}):i==="running"?l.jsxs("div",{className:"ui-tclc__section",children:[l.jsx("div",{className:"ui-tclc__section-head",children:l.jsx("span",{className:"ui-tclc__label",children:"Result"})}),l.jsx("p",{className:"ui-tclc__pending",children:"Waiting for result…"})]}):null,r===void 0&&s===void 0&&i==="success"&&l.jsx("p",{className:"ui-tclc__pending",children:"No arguments or result."})]})})})]})}const gr=640;function xr({label:t,value:e,cap:n}){const{text:i,json:r}=Ko(e),s=S.useRef(null),[o,c]=S.useState(!1),[p,g]=S.useState(0);S.useLayoutEffect(()=>{const d=s.current,A=d==null?void 0:d.firstElementChild;if(!d||!A)return;const m=()=>g(d.scrollHeight);m();const k=new ResizeObserver(m);return k.observe(A),()=>k.disconnect()},[i]);const f=p>n+24;return l.jsxs("div",{className:"ui-tclc__section",children:[l.jsxs("div",{className:"ui-tclc__section-head",children:[l.jsx("span",{className:"ui-tclc__label",children:t}),l.jsx(Wo,{text:i,label:t.toLowerCase()})]}),l.jsx("pre",{ref:s,className:"ui-tclc__code","data-capped":f&&!o||void 0,"data-scroll":f&&o&&p>gr||void 0,style:f?{maxHeight:o?Math.min(p,gr):n}:void 0,children:l.jsx("code",{children:r?Jo(i):i})}),f&&l.jsx("button",{type:"button",className:"ui-tclc__more","aria-expanded":o,onClick:()=>c(!o),children:o?"Show less":"Show all"})]})}function Wo({text:t,label:e}){const[n,i]=S.useState(!1);return S.useEffect(()=>{if(!n)return;const r=window.setTimeout(()=>i(!1),1400);return()=>window.clearTimeout(r)},[n]),l.jsxs("button",{type:"button",className:"ui-tclc__copy","data-copied":n||void 0,"aria-label":n?"Copied":`Copy ${e}`,title:n?"Copied":`Copy ${e}`,onClick:()=>el(t).then(r=>r&&i(!0)),children:[l.jsxs("svg",{className:"ui-tclc__copy-icon",viewBox:"0 0 16 16","aria-hidden":"true",children:[l.jsx("rect",{x:"5.5",y:"5.5",width:"8.5",height:"8.5",rx:"2"}),l.jsx("path",{d:"M10.5 3.75v-.25A1.5 1.5 0 0 0 9 2H3.5A1.5 1.5 0 0 0 2 3.5V9a1.5 1.5 0 0 0 1.5 1.5h.25"})]}),l.jsx("svg",{className:"ui-tclc__copy-done",viewBox:"0 0 16 16","aria-hidden":"true",children:l.jsx("path",{d:"M3.5 8.4 6.6 11.3 12.5 4.9",pathLength:1})})]})}function Go(){return l.jsxs("svg",{className:"ui-tclc__spinner",viewBox:"0 0 16 16","aria-hidden":"true",children:[l.jsx("circle",{cx:"8",cy:"8",r:"6"}),l.jsx("path",{d:"M8 2a6 6 0 0 1 6 6"})]})}function br(){return l.jsxs("svg",{className:"ui-tclc__err",viewBox:"0 0 16 16","aria-hidden":"true",children:[l.jsx("circle",{cx:"8",cy:"8",r:"7"}),l.jsx("path",{d:"M8 4.9v3.5M8 10.9v.1"})]})}function Zo(){return l.jsx("svg",{className:"ui-tclc__chevron",viewBox:"0 0 12 12","aria-hidden":"true",children:l.jsx("path",{d:"M3.5 5.25 6 7.75l2.5-2.5"})})}function Yo(){return l.jsx("svg",{viewBox:"0 0 16 16",children:l.jsx("path",{d:"M10.2 2.4a3.5 3.5 0 0 0-4.3 4.6L2.6 10.3a1.4 1.4 0 0 0 2 2L7.9 9a3.5 3.5 0 0 0 4.6-4.3l-2 2-1.6-.4-.4-1.6 1.7-2.3Z"})})}function Vo(t,e,n){const i=S.useRef(null),r=S.useRef(0),[s,o]=S.useState(null);return S.useEffect(()=>{if(!t){i.current!==null&&(r.current+=Date.now()-i.current,i.current=null,o(r.current));return}r.current=0,i.current=e??Date.now();const c=()=>o(r.current+Date.now()-(i.current??Date.now()));c();const p=window.setInterval(c,100);return()=>window.clearInterval(p)},[t,e,n]),s}function Xo(t,e){if(!e&&t<1e3)return`${Math.max(1,Math.round(t))}ms`;if(t<6e4)return`${(Math.floor(t/100)/10).toFixed(1)}s`;const n=Math.floor(t/1e3);if(n<3600)return`${Math.floor(n/60)}m ${String(n%60).padStart(2,"0")}s`;const i=Math.floor(n/3600);return i<24?`${i}h ${String(Math.floor(n/60)%60).padStart(2,"0")}m`:`${Math.floor(i/24)}d ${i%24}h`}function Ko(t){if(typeof t=="string"){const e=t.trim();if(e.startsWith("{")||e.startsWith("["))try{return{text:JSON.stringify(JSON.parse(e),null,2),json:!0}}catch{}return{text:t,json:!1}}try{const e=JSON.stringify(t,null,2);return e===void 0?{text:String(t),json:!1}:{text:e,json:!0}}catch{return{text:String(t),json:!1}}}const Qo=/("(?:[^"\\]|\\.)*")(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g;function Jo(t){const e=[],n=new RegExp(Qo.source,"g");let i=0,r;for(;r=n.exec(t);){if(r.index>i&&e.push(t.slice(i,r.index)),r[1]&&r[2])e.push(l.jsx("span",{className:"ui-tclc__t-key",children:r[1]},r.index),r[2]);else{const s=r[1]?"str":/^[tfn]/.test(r[0])?"lit":"num";e.push(l.jsx("span",{className:`ui-tclc__t-${s}`,children:r[0]},r.index))}i=r.index+r[0].length}return i<t.length&&e.push(t.slice(i)),e}async function el(t){try{return await navigator.clipboard.writeText(t),!0}catch{const e=document.createElement("textarea");e.value=t,e.style.cssText="position:fixed;opacity:0",document.body.appendChild(e),e.select();const n=document.execCommand("copy");return e.remove(),n}}const tl=`
/* Colors and motion as variables – override them on .ui-tclc / .ui-tclc-group */
.ui-tclc,
.ui-tclc-group {
  --ui-tclc-card: #ffffff;
  --ui-tclc-strong: var(--aui-ink, #000000);
  --ui-tclc-ink: var(--aui-ink, rgba(0, 0, 0, 0.88));
  --ui-tclc-text: var(--aui-muted, rgba(0, 0, 0, 0.61));
  --ui-tclc-muted: var(--aui-muted, rgba(0, 0, 0, 0.45));
  --ui-tclc-faint: var(--aui-placeholder, rgba(0, 0, 0, 0.27));
  --ui-tclc-icon: var(--aui-muted, rgba(0, 0, 0, 0.447));
  --ui-tclc-line: var(--aui-border, rgba(0, 0, 0, 0.06));
  --ui-tclc-wash: var(--aui-subtle, rgba(0, 0, 0, 0.03));
  --ui-tclc-wash-big: var(--aui-subtle, rgba(0, 0, 0, 0.015));
  /* The code panel: a 2% black frame, kept opaque so the fade of capped blocks can end on it */
  --ui-tclc-code: #fafafa;
  --ui-tclc-accent: rgba(0, 96, 226, 0.765);
  --ui-tclc-red: var(--aui-red, #f04438);
  --ui-tclc-red-bg: color-mix(in srgb, var(--aui-red, #f04438) 4%, transparent);
  --ui-tclc-red-line: color-mix(in srgb, var(--aui-red, #f04438) 14%, transparent);
  --ui-tclc-key: rgba(0, 0, 0, 0.88);
  --ui-tclc-str: color-mix(in srgb, var(--aui-cyan, #14b3f0) 90%, transparent);
  --ui-tclc-num: var(--aui-warning, #b25e00);
  --ui-tclc-lit: var(--aui-purple, #a651f0);
  --ui-tclc-shine: rgba(255, 255, 255, 0.82);
  /* Strokes are shadows: a 0.5px hairline plus a soft lift */
  --ui-tclc-shadow: 0 0 0 0.5px rgba(0, 0, 0, 0.06), 0 1px 1px -1px rgba(0, 0, 0, 0.1), 0 1px 2px 0 rgba(0, 0, 0, 0.05);
  --ui-tclc-focus: var(--aui-focus, rgba(0, 96, 226, 0.7));
  --ui-tclc-ease: var(--aui-ease, cubic-bezier(0.22, 1, 0.36, 1));
  --ui-tclc-mono: var(--aui-font-mono, ui-monospace, "SF Mono", Menlo, monospace);
  box-sizing: border-box;
  container-type: inline-size;
  min-width: 0;
  color: var(--ui-tclc-ink);
  font-family: var(--aui-font, "Inter", "InterVariable", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif);
  font-size: 13px;
  line-height: 20px;
  font-weight: 400;
  -webkit-font-smoothing: antialiased;
}
.ui-tclc *,
.ui-tclc-group * { box-sizing: border-box; }

.ui-tclc {
  position: relative;
  border-radius: var(--aui-radius-lg, 10px);
  background: var(--aui-surface, var(--ui-tclc-card));
  box-shadow: var(--aui-shadow-card, var(--ui-tclc-shadow));
}
.ui-tclc-sr {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

/* Header row: icon, name + summary, status, chevron – everything truncates before it overflows */
.ui-tclc__head {
  all: unset;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 44px;
  padding: 0 14px;
  border-radius: var(--aui-radius-lg, 10px);
  cursor: pointer;
  transition: background-color 160ms ease, border-radius 0ms linear 380ms;
}
.ui-tclc[data-open] .ui-tclc__head {
  border-radius: var(--aui-radius-lg, 10px) var(--aui-radius-lg, 10px) 0 0;
  transition: background-color 160ms ease;
}
.ui-tclc__head:focus-visible,
.ui-tclc-group__head:focus-visible,
.ui-tclc__copy:focus-visible,
.ui-tclc__more:focus-visible,
.ui-tclc__retry:focus-visible {
  outline: 2px solid var(--ui-tclc-focus);
  outline-offset: 2px;
}
@media (hover: hover) {
  .ui-tclc__head:hover { background: var(--ui-tclc-wash-big); }
  .ui-tclc__head:hover .ui-tclc__chevron { stroke: var(--ui-tclc-ink); }
  .ui-tclc-group__head:hover { background: var(--ui-tclc-wash); color: var(--ui-tclc-ink); }
  .ui-tclc__copy:hover { background: var(--ui-tclc-wash-big); color: var(--ui-tclc-ink); }
  .ui-tclc__more:hover { color: var(--ui-tclc-ink); }
  .ui-tclc__retry:hover { background: var(--ui-tclc-wash-big); }
}

/* The tool's icon: a plain 16px glyph, no tile */
.ui-tclc__icon {
  display: grid;
  place-items: center;
  flex: none;
  width: 16px;
  height: 16px;
  color: var(--ui-tclc-icon);
}
.ui-tclc__icon > svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.4; stroke-linecap: round; stroke-linejoin: round; }

.ui-tclc__main {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex: 1;
  min-width: 0;
}
.ui-tclc__name {
  flex: 0 1 auto;
  max-width: 55%;
  overflow: hidden;
  color: var(--ui-tclc-strong);
  font-family: var(--ui-tclc-mono);
  font-size: 12px;
  font-weight: 500;
  letter-spacing: 0;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ui-tclc__summary {
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
  color: var(--ui-tclc-text);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-tclc__status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
  color: var(--ui-tclc-muted);
  font-size: 12px;
  line-height: 16px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  animation: ui-tclc-in 360ms var(--ui-tclc-ease) backwards;
}
.ui-tclc[data-status="error"] .ui-tclc__status { color: var(--ui-tclc-red); font-weight: 500; }
.ui-tclc__status > svg { width: 14px; height: 14px; flex: none; fill: none; stroke-linecap: round; stroke-linejoin: round; }
.ui-tclc__spinner circle { stroke: var(--ui-tclc-line); stroke-width: 1.6; }
.ui-tclc__spinner path { stroke: var(--ui-tclc-accent); stroke-width: 1.6; }
.ui-tclc__spinner { animation: ui-tclc-spin 800ms linear infinite; }
/* Done: a solid blue dot whose white check draws itself */
.ui-tclc__ok { animation: ui-tclc-pop 460ms cubic-bezier(0.34, 1.56, 0.64, 1) both; }
.ui-tclc__ok circle { fill: var(--ui-tclc-accent); }
.ui-tclc__ok path { stroke: #fff; stroke-width: 1.5; stroke-dasharray: 1; stroke-dashoffset: 1; animation: ui-tclc-draw 360ms var(--ui-tclc-ease) 160ms forwards; }
.ui-tclc__err circle { fill: var(--ui-tclc-red); }
.ui-tclc__err path { stroke: #fff; stroke-width: 1.6; stroke-linecap: round; }

.ui-tclc__chevron {
  flex: none;
  width: 12px;
  height: 12px;
  fill: none;
  stroke: var(--ui-tclc-icon);
  stroke-width: 1.2;
  stroke-linecap: round;
  stroke-linejoin: round;
  transition: transform 360ms var(--ui-tclc-ease), stroke 160ms ease;
}
.ui-tclc[data-open] > .ui-tclc__head .ui-tclc__chevron,
.ui-tclc-group[data-open] > .ui-tclc-group__head .ui-tclc__chevron { transform: rotate(180deg); }

/* Body: grows from 0fr to 1fr, so the height animates without measuring */
.ui-tclc__body {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition: grid-template-rows 380ms var(--ui-tclc-ease), opacity 240ms ease;
}
.ui-tclc[data-open] > .ui-tclc__body,
.ui-tclc-group[data-open] > .ui-tclc__body {
  grid-template-rows: 1fr;
  opacity: 1;
}
.ui-tclc__clip { min-height: 0; overflow: hidden; }
.ui-tclc__sections {
  display: grid;
  gap: 14px;
  padding: 12px 14px 14px;
  border-top: 0.5px solid var(--ui-tclc-line);
}

.ui-tclc__section { display: grid; gap: 6px; min-width: 0; }
.ui-tclc__section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-height: 28px;
}
/* Tiny uppercase labels: "ARGUMENTS", "RESULT" */
.ui-tclc__label {
  color: var(--ui-tclc-muted);
  font-size: 10px;
  line-height: 16px;
  font-weight: 500;
  letter-spacing: 0.5px;
  text-transform: uppercase;
}
.ui-tclc__pending { margin: 0; color: var(--ui-tclc-muted); font-size: 12px; line-height: 16px; }

/* Copy: a small white icon button with the card's hairline */
.ui-tclc__copy {
  all: unset;
  position: relative;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: calc(var(--aui-radius-sm, 5px) + 1px);
  background: var(--aui-surface, var(--ui-tclc-card));
  box-shadow: var(--ui-tclc-shadow);
  color: var(--ui-tclc-icon);
  cursor: pointer;
  transition: background-color 160ms ease, color 160ms ease;
}
.ui-tclc__copy svg {
  position: absolute;
  width: 16px;
  height: 16px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.4;
  stroke-linecap: round;
  stroke-linejoin: round;
  transition: opacity 200ms ease, transform 320ms var(--ui-tclc-ease), filter 200ms ease;
}
.ui-tclc__copy-icon rect { fill: currentColor; stroke: none; }
.ui-tclc__copy-done { opacity: 0; transform: scale(0.6); filter: blur(2px); stroke-width: 1.7; }
.ui-tclc__copy[data-copied] { color: var(--ui-tclc-accent); }
.ui-tclc__copy[data-copied] .ui-tclc__copy-icon { opacity: 0; transform: scale(0.6); filter: blur(2px); }
.ui-tclc__copy[data-copied] .ui-tclc__copy-done { opacity: 1; transform: none; filter: none; }

/* Code: a faint panel with a 0.5px frame; wraps instead of scrolling sideways, capped blocks fade out */
.ui-tclc__code {
  position: relative;
  margin: 0;
  padding: 10px 12px;
  overflow: hidden;
  border-radius: calc(var(--aui-radius-sm, 5px) + 3px);
  background: var(--ui-tclc-code);
  box-shadow: inset 0 0 0 0.5px var(--ui-tclc-line);
  color: var(--ui-tclc-muted);
  font-family: var(--ui-tclc-mono);
  font-size: 12px;
  line-height: 20px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  tab-size: 2;
  transition: max-height 420ms var(--ui-tclc-ease);
}
.ui-tclc__code code { display: block; font: inherit; }
.ui-tclc__code::after {
  content: "";
  position: absolute;
  left: 0.5px;
  right: 0.5px;
  bottom: 0.5px;
  height: 56px;
  border-radius: 0 0 calc(var(--aui-radius-sm, 5px) + 2.5px) calc(var(--aui-radius-sm, 5px) + 2.5px);
  background: linear-gradient(to bottom, transparent, var(--ui-tclc-code));
  opacity: 0;
  transition: opacity 240ms ease;
  pointer-events: none;
}
.ui-tclc__code[data-capped]::after { opacity: 1; }
.ui-tclc__code[data-scroll] { overflow-y: auto; overscroll-behavior: contain; }
.ui-tclc__t-key { color: var(--ui-tclc-key); }
.ui-tclc__t-str { color: var(--ui-tclc-str); }
.ui-tclc__t-num { color: var(--ui-tclc-num); }
.ui-tclc__t-lit { color: var(--ui-tclc-lit); }

.ui-tclc__more {
  all: unset;
  justify-self: start;
  padding: 2px 4px;
  margin-left: -4px;
  border-radius: 6px;
  color: var(--ui-tclc-text);
  font-size: 12px;
  line-height: 16px;
  font-weight: 500;
  cursor: pointer;
  transition: color 160ms ease;
}

/* Error: the message on a faint red panel and an optional white Retry button */
.ui-tclc__error {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 44px;
  padding: 8px 8px 8px 12px;
  border-radius: calc(var(--aui-radius-sm, 5px) + 3px);
  background: var(--ui-tclc-red-bg);
  box-shadow: inset 0 0 0 0.5px var(--ui-tclc-red-line);
}
.ui-tclc__error > .ui-tclc__err { flex: none; align-self: flex-start; width: 16px; height: 16px; margin-top: 6px; }
.ui-tclc__error-text {
  flex: 1;
  min-width: 0;
  /* A stack trace stops at 10 lines and scrolls, so Retry and the arguments stay close */
  max-height: 200px;
  margin: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  white-space: pre-line;
  color: var(--ui-tclc-red);
  font-size: 13px;
  line-height: 20px;
  overflow-wrap: anywhere;
}
.ui-tclc__retry {
  all: unset;
  box-sizing: border-box;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
  height: 28px;
  padding: 0 10px 0 6px;
  border-radius: calc(var(--aui-radius-sm, 5px) + 1px);
  background: var(--aui-surface, var(--ui-tclc-card));
  box-shadow: var(--ui-tclc-shadow);
  color: var(--ui-tclc-strong);
  font-size: 13px;
  line-height: 20px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 160ms ease;
}
.ui-tclc__retry svg { width: 16px; height: 16px; fill: none; stroke: var(--ui-tclc-icon); stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
.ui-tclc__retry:active svg { transform: rotate(-60deg); transition: transform 200ms var(--ui-tclc-ease); }

/* Group: one quiet line with the tool icons stacked on small white tiles, the cards below */
.ui-tclc-group { display: grid; }
.ui-tclc-group__head {
  all: unset;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 8px;
  justify-self: start;
  max-width: 100%;
  min-height: 32px;
  margin-left: -6px;
  padding: 4px 10px 4px 6px;
  border-radius: calc(var(--aui-radius, 7px) + 1px);
  color: var(--ui-tclc-ink);
  cursor: pointer;
  transition: background-color 160ms ease, color 160ms ease;
}
.ui-tclc-group__stack { display: flex; flex: none; padding: 0.5px; }
.ui-tclc-group__stack .ui-tclc__icon {
  width: 22px;
  height: 22px;
  border-radius: 6px;
  background: var(--ui-tclc-card);
  box-shadow: var(--ui-tclc-shadow);
  animation: ui-tclc-pop 420ms var(--ui-tclc-ease) both;
}
.ui-tclc-group__stack .ui-tclc__icon + .ui-tclc__icon { margin-left: -4px; }
.ui-tclc-group__stack .ui-tclc__icon > svg { width: 12px; height: 12px; stroke-width: 1.5; }
.ui-tclc-group__title {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
  white-space: nowrap;
  animation: ui-tclc-in 360ms var(--ui-tclc-ease) backwards;
}
.ui-tclc-group__label {
  position: relative;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  color: inherit;
  font-weight: 500;
}
.ui-tclc-group__label.ui-tclc__shine { color: var(--ui-tclc-muted); }
.ui-tclc-group__failed { flex: none; color: var(--ui-tclc-red); }
.ui-tclc-group__time { flex: none; color: var(--ui-tclc-faint); font-variant-numeric: tabular-nums; }
.ui-tclc-group__list { display: grid; gap: 8px; padding: 6px 0 2px; }

/* A soft light sweeping over "Using tools…" */
.ui-tclc__shine::after {
  content: attr(data-text);
  content: attr(data-text) / "";
  position: absolute;
  inset: 0;
  white-space: nowrap;
  color: transparent;
  background: linear-gradient(90deg, transparent 38%, var(--ui-tclc-shine) 50%, transparent 62%) 100% 0 / 300% 100% no-repeat;
  -webkit-background-clip: text;
  background-clip: text;
  animation: ui-tclc-sweep 1.8s linear infinite;
  pointer-events: none;
}

@keyframes ui-tclc-in {
  from { opacity: 0; transform: translateY(3px); filter: blur(2px); }
  to { opacity: 1; transform: none; filter: none; }
}
@keyframes ui-tclc-pop {
  from { opacity: 0; transform: scale(0.6); }
  to { opacity: 1; transform: none; }
}
@keyframes ui-tclc-spin { to { transform: rotate(360deg); } }
@keyframes ui-tclc-draw { to { stroke-dashoffset: 0; } }
@keyframes ui-tclc-sweep {
  from { background-position: 100% 0; }
  to { background-position: 0% 0; }
}

/* Narrow (phones): a little less padding, the summary gives way first */
@container (max-width: 360px) {
  .ui-tclc__head { gap: 8px; padding: 0 12px; }
  .ui-tclc__sections { padding: 12px 12px 12px; }
}
/* Touch screens: bigger tap targets */
@media (pointer: coarse) {
  .ui-tclc__head { min-height: 52px; }
}
@media (prefers-reduced-motion: reduce) {
  .ui-tclc *,
  .ui-tclc-group *,
  .ui-tclc *::after,
  .ui-tclc-group *::after {
    animation-duration: 1ms !important;
    animation-delay: 0ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 1ms !important;
  }
  .ui-tclc__shine::after { display: none; }
  .ui-tclc__ok path { stroke-dashoffset: 0; }
}

/* Dark mode: follows a .dark class or data-theme="dark" on any ancestor, e.g. <html> */
:where(.dark, [data-theme="dark"]) .ui-tclc,
:where(.dark, [data-theme="dark"]) .ui-tclc-group {
  --ui-tclc-card: #1c1c1e;
  --ui-tclc-strong: var(--aui-ink, #ffffff);
  --ui-tclc-ink: var(--aui-ink, rgba(255, 255, 255, 0.9));
  --ui-tclc-text: var(--aui-muted, rgba(255, 255, 255, 0.62));
  --ui-tclc-muted: var(--aui-muted, rgba(255, 255, 255, 0.46));
  --ui-tclc-faint: var(--aui-placeholder, rgba(255, 255, 255, 0.3));
  --ui-tclc-icon: var(--aui-muted, rgba(255, 255, 255, 0.5));
  --ui-tclc-line: var(--aui-border, rgba(255, 255, 255, 0.08));
  --ui-tclc-wash: var(--aui-subtle, rgba(255, 255, 255, 0.04));
  --ui-tclc-wash-big: var(--aui-subtle, rgba(255, 255, 255, 0.025));
  --ui-tclc-code: #212123;
  --ui-tclc-accent: var(--aui-blue, #4fb0fe);
  --ui-tclc-red: var(--aui-danger, #ff8a7a);
  --ui-tclc-red-bg: color-mix(in srgb, var(--aui-red, #ff6b5f) 7%, transparent);
  --ui-tclc-red-line: color-mix(in srgb, var(--aui-red, #ff6b5f) 18%, transparent);
  --ui-tclc-key: rgba(255, 255, 255, 0.9);
  --ui-tclc-str: var(--aui-cyan, #5cc6ee);
  --ui-tclc-num: var(--aui-orange, #f2a15c);
  --ui-tclc-lit: #cfaff5;
  --ui-tclc-shine: #ffffff;
  --ui-tclc-shadow: 0 0 0 0.5px rgba(255, 255, 255, 0.1), 0 1px 2px 0 rgba(0, 0, 0, 0.4);
  --ui-tclc-focus: var(--aui-focus, rgba(77, 141, 255, 0.8));
}
`,Ur=["帮我打开 Hacker News 挑 3 条有意思的新闻","在沙箱里写个 Python 脚本算算今年还剩几天","设个 10 分钟后的提醒，喊我起来活动一下"],nl=[{icon:"terminal",title:"自带 Docker 小黑屋",desc:"每个对话都有独立沙箱，写脚本、改文件、跑测试随便折腾，搞炸了也不会波及你的本机。"},{icon:"browser",title:"会自己上网，随时让你抢方向盘",desc:"内置云端浏览器，翻文档、点按钮自己来；撞见登录或验证码时，点「接管浏览器」你来过关，完事再交还。"},{icon:"clock",title:"长了记性，还揣着小闹钟",desc:"聊多了会悄悄记住你的偏好，也能定一次性或周期任务——到点自动开工，关了网页照样给你办妥。"},{icon:"search",title:"顺手搜全网，拒绝一本正经胡说",desc:"拿不准的新鲜事直接联网查，查完再开口，省得你替我二次核对。"}],il=new Intl.DateTimeFormat("zh-CN",{dateStyle:"short",timeStyle:"short"});function rl({hasSessions:t,disabled:e,onCreate:n,onPick:i}){return l.jsxs("section",{className:"overview",children:[l.jsx("img",{src:"/favicon.svg",alt:"",width:"48",height:"48"}),l.jsx("h2",{children:"嗨，我是 Swift"}),l.jsx("p",{className:"lead",children:"不只是陪聊的对话框——我自带代码沙箱、云端浏览器，还长了记性和小闹钟，随时准备替你跑腿。"}),l.jsx("div",{className:"cap-grid",children:nl.map(r=>l.jsxs("article",{className:"cap-card",children:[l.jsxs("div",{className:"cap-head",children:[l.jsx(ge,{name:r.icon}),l.jsx("h3",{children:r.title})]}),l.jsx("p",{children:r.desc})]},r.title))}),l.jsxs("div",{className:"overview-cta",children:[l.jsx(xe,{size:"lg",icon:l.jsx(ge,{name:"plus"}),disabled:e,onClick:n,children:"新建一个对话"}),l.jsx("p",{children:t?"从左侧挑一位老搭档继续，或者直接在下面发一句话开新坑。":"还没建对话？点上面按钮，或者直接发一句话，我顺手帮你建好。"})]}),l.jsx("div",{className:"welcome-ideas",children:Ur.map(r=>l.jsxs("button",{disabled:e,onClick:()=>i(r),children:[r,l.jsx(ge,{name:"arrow"})]},r))})]})}function al({messages:t,pending:e}){var r;const n=t.findLast(s=>s.type==="answer"),i=e&&((r=t.at(-1))==null?void 0:r.type)==="tool_call"&&t.at(-1).result===void 0;return l.jsxs("div",{className:"messages","aria-live":"polite",children:[t.map((s,o)=>{var p;const c=l.jsx("time",{dateTime:new Date(s.at).toISOString(),children:il.format(s.at)});if(s.type==="user")return l.jsxs("article",{className:"user",children:[s.source==="cron"&&l.jsx("small",{children:"定时任务"}),l.jsx("p",{children:s.content}),s.failed&&l.jsx("span",{role:"alert",children:"未发送 · "}),c]},o);if(s.type==="tool_call"||s.type==="tool_result"){const g=(p=s.result)==null?void 0:p.startsWith("ERROR:");return s.result===void 0&&!(i&&o===t.length-1)?l.jsxs("details",{children:[l.jsxs("summary",{children:[s.name," · 暂无结果"]}),l.jsx("pre",{children:s.args})]},o):l.jsx(Ho,{name:s.name,args:s.args,startedAt:s.at,duration:s.duration,status:g?"error":s.result===void 0?"running":"success",error:g?s.result:void 0,result:g?void 0:s.result},o)}return s.type==="error"?l.jsx("div",{role:"alert",children:s.content},o):l.jsxs("article",{"data-ui-message":"",className:"answer",children:[l.jsx("img",{width:"28",height:"28",src:"/favicon.svg",alt:"Agent"}),l.jsxs("div",{children:[l.jsx("div",{className:"md",dangerouslySetInnerHTML:{__html:Ro(s.content||"（空回复）")}}),l.jsxs("div",{className:"meta",children:[s===n&&c,l.jsx(zo,{text:s.content,actions:["copy"],label:"消息操作"})]})]})]},o)}),e&&!i&&l.jsx(Fo,{variant:"plain",phases:["正在处理"]})]})}function ll(){const{sessions:t,active:e,loading:n,creating:i,notice:r,select:s,create:o,remove:c,send:p,stop:g}=Sa(),[f,d]=S.useState(""),[A,m]=S.useState(!1),[k,T]=S.useState(""),[v,_]=S.useState(""),b=S.useRef(null),w=S.useRef(null),j=(e==null?void 0:e.messages)||[],L=e==null?void 0:e.pending,D=n||i||L;S.useEffect(()=>{function C(Y){var ae,$;Y.key!=="Escape"||b.current.open||(A?m(!1):(f==="preview"||($=(ae=Y.target).closest)!=null&&$.call(ae,"#browser-panel"))&&d(""))}return window.addEventListener("keydown",C),()=>window.removeEventListener("keydown",C)},[A,f]),S.useLayoutEffect(()=>{w.current.scrollTop=w.current.scrollHeight},[e,j.length,L]),S.useEffect(()=>{(!e||f==="preview"&&!e.frame)&&d("")},[e,e==null?void 0:e.frame,f]);function X(){T(""),b.current.querySelector("form").reset(),b.current.showModal()}async function P(C){C.preventDefault();const Y=new FormData(C.currentTarget).get("name").trim();if(!Y)return T("请输入名称");try{await o(Y),d(""),m(!1),_(""),b.current.close()}catch(ae){T(ae.message)}}function M(C){D||!C.trim()||(e||d(""),p(C.trim()),_(""))}return l.jsxs("div",{className:"workspace",children:[l.jsxs("aside",{className:"sidebar"+(A?" open":""),children:[l.jsx(va,{onHome:()=>{s(null),d(""),m(!1)}}),l.jsx(xe,{size:"lg",icon:l.jsx(ge,{name:"plus"}),disabled:n||i,onClick:X,children:"新对话"}),l.jsx("small",{children:"我的对话"}),l.jsx("nav",{"aria-label":"会话列表",children:t.map(C=>l.jsxs("div",{className:e===C?"selected":"",children:[l.jsxs("button",{className:"pick",title:C.title,"aria-current":e===C,onClick:()=>{e!==C&&(s(C),d(""),_("")),m(!1)},children:[l.jsx(ge,{name:"chat"}),l.jsx("span",{children:C.title})]}),l.jsx(xe,{variant:"ghost",size:"sm","aria-label":"删除 "+C.title,icon:l.jsx(ge,{name:"delete"}),onClick:()=>{confirm("确定删除「"+C.title+"」及其聊天记录？")&&(e===C&&d(""),c(C))}})]},C.id))}),l.jsxs("footer",{children:[l.jsx(ge,{name:"user"}),l.jsx("span",{children:Gn.name()}),l.jsx(xe,{variant:"ghost","aria-label":"退出登录",title:"退出登录",icon:l.jsx(ge,{name:"logout"}),onClick:()=>{Gn.clear(),location.replace("/login")}})]})]}),A&&l.jsx("button",{className:"scrim","aria-label":"收起侧栏",onClick:()=>m(!1)}),l.jsxs("main",{id:"main",children:[l.jsxs("header",{children:[l.jsx("button",{className:"menu","aria-label":"打开侧栏","aria-expanded":A,onClick:()=>m(!0),children:l.jsx(ge,{name:"menu"})}),l.jsx("h1",{children:e?e.title:"Swift 概览"}),e&&!f&&e.frame&&l.jsx(xe,{variant:"ghost",onClick:()=>d("preview"),children:"查看浏览器"}),e&&!f&&l.jsx(xe,{variant:"secondary",disabled:n,icon:l.jsx(ge,{name:"browser"}),onClick:()=>d("control"),children:"接管浏览器"})]}),l.jsx("div",{className:"scroll",ref:w,children:n?l.jsx("p",{role:"status",children:"正在加载对话…"}):e?j.length?l.jsx(al,{messages:j,pending:L},e.id):l.jsxs("section",{className:"welcome",children:[l.jsx("img",{src:"/favicon.svg",alt:"",width:"46",height:"46"}),l.jsx("h2",{children:"今天想做什么？"}),l.jsx("div",{className:"welcome-ideas",children:Ur.map(C=>l.jsxs("button",{disabled:D,onClick:()=>M(C),children:[C,l.jsx(ge,{name:"arrow"})]},C))})]}):l.jsx(rl,{hasSessions:t.length>0,disabled:D,onCreate:X,onPick:M})}),l.jsxs("div",{className:"dock",children:[(r||(e==null?void 0:e.disconnected))&&l.jsx("p",{role:"alert",children:r||"连接断开，正在重连…"}),l.jsxs("form",{className:"composer",onSubmit:C=>{C.preventDefault(),M(v)},children:[l.jsx("textarea",{"aria-label":"输入消息",rows:1,placeholder:e?"给 Agent 发送消息…":"随便说一句，立即开启一个新对话…",value:v,disabled:!!D,onChange:C=>_(C.target.value),onKeyDown:C=>{C.key==="Enter"&&!C.shiftKey&&!C.nativeEvent.isComposing&&(C.preventDefault(),M(v))}}),L?l.jsx(xe,{size:"lg","aria-label":"停止",onClick:g,icon:l.jsx("span",{className:"stop"})},"stop"):l.jsx(xe,{size:"lg",type:"submit",disabled:D||!v.trim(),"aria-label":"发送",icon:l.jsx(ge,{name:"up"})},"send")]})]})]}),e&&f&&(f!=="preview"||e.frame)&&l.jsx(Oo,{botId:e.id,mode:f,setMode:d,frame:e.frame},e.id),l.jsx("dialog",{ref:b,"aria-labelledby":"dialog-title",children:l.jsxs("form",{onSubmit:P,children:[l.jsx("h2",{id:"dialog-title",children:"新建对话"}),l.jsx(Ta,{name:"name",required:!0,maxLength:64,label:"Bot 名称",autoComplete:"off",placeholder:"例如：Go 助手",error:k}),l.jsxs("div",{children:[l.jsx(xe,{variant:"secondary",disabled:i,onClick:()=>b.current.close(),children:"取消"}),l.jsx(xe,{type:"submit",loading:i,children:"创建"})]})]})})]})}export{ll as default};
