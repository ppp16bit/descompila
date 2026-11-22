export type Point = {x:number;y:number};
export type Geometry = 'rectangle'|'ellipse'|'triangle'|'diamond'|'line';
export type Tool = 'pointer'|'pencil'|'arrow'|Geometry|'text'|'eraser';
export type Erasure = {from:Point;to:Point;radius:number};
export type Shape = {id:number;tool:Exclude<Tool,'pointer'|'eraser'>;points:Point[];text?:string;color?:string;erasures?:Erasure[]};
export const boardColors = [
 {name:'Oliva',value:'#9ca86e'},{name:'Dourado',value:'#c9a554'},
 {name:'Claro',value:'#c2c2b0'},{name:'Terracota',value:'#d38a7c'},
 {name:'Azul',value:'#8ca5a3'},{name:'Lilás',value:'#b29caf'},
] as const;
export const defaultBoardColor = boardColors[0].value;
export function recolorShape(shape:Shape,color:string):Shape{return {...shape,color};}
export const geometries:ReadonlyArray<{id:Geometry;name:string}> = [
 {id:'rectangle',name:'Retângulo'},{id:'ellipse',name:'Elipse / círculo'},
 {id:'triangle',name:'Triângulo'},{id:'diamond',name:'Losango'},{id:'line',name:'Linha'},
];
export function isGeometry(tool:Tool):tool is Geometry{return geometries.some(shape=>shape.id===tool);}
export function moveShape(shape:Shape,dx:number,dy:number):Shape{
 const move=(p:Point)=>({x:p.x+dx,y:p.y+dy});
 return {...shape,points:shape.points.map(move),...(shape.erasures?{erasures:shape.erasures.map(erase=>({...erase,from:move(erase.from),to:move(erase.to)}))}:{})};
}
function segment(p:Point,a:Point,b:Point){const length=(b.x-a.x)**2+(b.y-a.y)**2;const t=length?Math.max(0,Math.min(1,((p.x-a.x)*(b.x-a.x)+(p.y-a.y)*(b.y-a.y))/length)):0;return Math.hypot(p.x-a.x-t*(b.x-a.x),p.y-a.y-t*(b.y-a.y));}
export function shapeBounds(shape:Shape){const a=shape.points[0],b=shape.points.at(-1)!;return {x:Math.min(a.x,b.x),y:Math.min(a.y,b.y),width:Math.abs(a.x-b.x),height:Math.abs(a.y-b.y)};}
export function shapeExtent(shape:Shape){
 // A conservative mask extent also accommodates wide fallback glyphs and emoji.
 if(shape.tool==='text'){const p=shape.points[0];return {x:p.x-4,y:p.y-24,width:Math.max(8,(shape.text?.length??0)*24+8),height:32};}
 let x=Infinity,y=Infinity,right=-Infinity,bottom=-Infinity;
 for(const point of shape.points){x=Math.min(x,point.x);y=Math.min(y,point.y);right=Math.max(right,point.x);bottom=Math.max(bottom,point.y);}
 return {x,y,width:right-x,height:bottom-y};
}
export function eraseShape(shape:Shape,from:Point,to:Point,radius=10):Shape{
 return eraseAlong(shape,[from,to],radius);
}
export function eraseAlong(shape:Shape,points:Point[],radius=10):Shape{
 const bounds=shapeExtent(shape),margin=radius+8;
 const cuts: Erasure[] = [];
 for (let i=points.length===1?0:1;i<points.length;i++) {
  const from=points[Math.max(0,i-1)],to=points[i];
  if(Math.max(from.x,to.x)<bounds.x-margin||Math.min(from.x,to.x)>bounds.x+bounds.width+margin||Math.max(from.y,to.y)<bounds.y-margin||Math.min(from.y,to.y)>bounds.y+bounds.height+margin)continue;
  cuts.push({from:{...from},to:{...to},radius});
 }
 return cuts.length ? {...shape,erasures:[...(shape.erasures??[]),...cuts]} : shape;
}
export function isErased(shape:Shape,p:Point){return shape.erasures?.some(erase=>segment(p,erase.from,erase.to)<=erase.radius)??false;}
export function polygonPoints(shape:Shape):Point[]{const {x,y,width:w,height:h}=shapeBounds(shape);return shape.tool==='triangle'?[{x:x+w/2,y},{x:x+w,y:y+h},{x,y:y+h}]:[{x:x+w/2,y},{x:x+w,y:y+h/2},{x:x+w/2,y:y+h},{x,y:y+h/2}];}
export function hitShape(shape:Shape,p:Point){
 if(isErased(shape,p))return false;
 const a=shape.points[0],b=shape.points.at(-1)!;
 if(shape.tool==='text')return p.x>=a.x-8&&p.x<=a.x+(shape.text?.length??0)*12+8&&p.y>=a.y-24&&p.y<=a.y+8;
 if(shape.tool==='rectangle')return p.x>=Math.min(a.x,b.x)-8&&p.x<=Math.max(a.x,b.x)+8&&p.y>=Math.min(a.y,b.y)-8&&p.y<=Math.max(a.y,b.y)+8;
 if(shape.tool==='ellipse'){
  const {x,y,width,height}=shapeBounds(shape),rx=width/2,ry=height/2;
  if(!rx||!ry)return segment(p,a,b)<12;
  return ((p.x-x-rx)/(rx+8))**2+((p.y-y-ry)/(ry+8))**2<=1;
 }
 if(shape.tool==='triangle'||shape.tool==='diamond'){
  const vertices=polygonPoints(shape);
  if(vertices.some((v,i)=>segment(p,v,vertices[(i+1)%vertices.length])<8))return true;
  let inside=false;
  for(let i=0,j=vertices.length-1;i<vertices.length;j=i++){
   const u=vertices[i],v=vertices[j];
   if((u.y>p.y)!==(v.y>p.y)&&p.x<(v.x-u.x)*(p.y-u.y)/(v.y-u.y)+u.x)inside=!inside;
  }
  return inside;
 }
 if(shape.tool==='arrow'||shape.tool==='line')return segment(p,a,b)<12;
 return shape.points.some((point,i)=>segment(p,point,shape.points[Math.max(0,i-1)])<12);
}
