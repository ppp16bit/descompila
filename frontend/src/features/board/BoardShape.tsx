import {defaultBoardColor,polygonPoints,shapeBounds,shapeExtent,type Shape} from './model';

export function BoardShape({shape,prefix,selected}:{shape:Shape;prefix:string;selected:boolean}){
 const a=shape.points[0],b=shape.points.at(-1)!,bounds=shapeBounds(shape),extent=shapeExtent(shape);
 const color=shape.color??(shape.tool==='text'?'#c2c2b0':defaultBoardColor),mask=`${prefix}-cut-${shape.id}`,arrow=`${prefix}-arrow-${shape.id}`;
 return <g data-shape={shape.id} data-color={color} className={selected?'is-selected':''}>
  <defs>
   {shape.tool==='arrow'&&<marker id={arrow} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0 10 5 0 10" style={{fill:color,stroke:'none'}}/></marker>}
   {shape.erasures?.length? <mask id={mask} maskUnits="userSpaceOnUse" x={extent.x-24} y={extent.y-24} width={Math.max(48,extent.width+48)} height={Math.max(48,extent.height+48)} style={{maskType:'luminance'}}>
    <rect x={extent.x-24} y={extent.y-24} width={Math.max(48,extent.width+48)} height={Math.max(48,extent.height+48)} style={{fill:'white',stroke:'none'}}/>
    {shape.erasures.map((erase,index)=>erase.from.x===erase.to.x&&erase.from.y===erase.to.y?
     <circle key={index} cx={erase.from.x} cy={erase.from.y} r={erase.radius} style={{fill:'black',stroke:'none'}}/>:
     <path key={index} d={`M${erase.from.x} ${erase.from.y} L${erase.to.x} ${erase.to.y}`} style={{fill:'none',stroke:'black',strokeWidth:erase.radius*2,strokeLinecap:'round',strokeLinejoin:'round'}}/>) }
   </mask>:null}
  </defs>
  <g className="board-shape-ink" mask={shape.erasures?.length?`url(#${mask})`:undefined} style={{stroke:color,fill:'none'}}>
   {shape.tool==='text'?<text x={a.x} y={a.y} style={{fill:color,stroke:'none'}}>{shape.text}</text>:
    shape.tool==='rectangle'?<rect {...bounds}/>:
    shape.tool==='ellipse'?<ellipse cx={bounds.x+bounds.width/2} cy={bounds.y+bounds.height/2} rx={bounds.width/2} ry={bounds.height/2}/>:
    shape.tool==='triangle'||shape.tool==='diamond'?<polygon points={polygonPoints(shape).map(point=>`${point.x},${point.y}`).join(' ')}/>:
    shape.tool==='arrow'||shape.tool==='line'?<path markerEnd={shape.tool==='arrow'?`url(#${arrow})`:undefined} d={`M${a.x} ${a.y} L${b.x} ${b.y}`}/>:
    <polyline points={shape.points.map(point=>`${point.x},${point.y}`).join(' ')}/>}
  </g>
  {selected&&<rect className="board-selection-box" x={extent.x-5} y={extent.y-5} width={Math.max(10,extent.width+10)} height={Math.max(10,extent.height+10)} style={{fill:'none',stroke:'var(--ws-gold)',strokeWidth:1,strokeDasharray:'4 4',pointerEvents:'none'}}/>}
 </g>;
}
