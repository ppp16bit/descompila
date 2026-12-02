import { ViewPlugin, type EditorView, type ViewUpdate } from '@codemirror/view';
import { inlineDiagnosticClass } from './live-diagnostics';

type Bounds = {left:number;top:number;right:number;bottom:number};
type Size = {width:number;height:number};

/** Place the name after the code when it fits, and beside the line otherwise. */
export function remoteLabelPosition(caret:Bounds, label:Size, viewport:Bounds, codeEnd?:number) {
  const inset=6;
  const width=Math.min(label.width,180,Math.max(0,viewport.right-viewport.left-inset*2));
  const inline=codeEnd!==undefined&&codeEnd>=caret.right-2&&codeEnd+12+width<=viewport.right-inset;
  const left=inline?codeEnd+12:Math.max(viewport.left+inset,Math.min(caret.left,viewport.right-inset-width));
  const visible=caret.bottom>=viewport.top&&caret.top<=viewport.bottom&&caret.right>=viewport.left&&caret.left<=viewport.right;
  if(inline)return {left,top:Math.max(viewport.top+inset,Math.min(caret.top+(caret.bottom-caret.top-label.height)/2,viewport.bottom-inset-label.height)),maxWidth:width,visible,inline};
  let top=caret.top-label.height-3;
  if(top<viewport.top+inset)top=caret.bottom+3;
  top=Math.max(viewport.top+inset,Math.min(top,viewport.bottom-inset-label.height));
  return {left,top,maxWidth:Math.min(180,Math.max(0,viewport.right-viewport.left-inset*2)),visible,inline};
}

// Yjs still owns cursor creation and identity. Only the label's presentation is
// measured here, outside document transactions and without affecting code width.
export const remotePresence = ViewPlugin.fromClass(class {
  constructor(readonly view:EditorView){this.measure();}
  update(update:ViewUpdate){if(update.transactions.length||update.viewportChanged||update.geometryChanged)this.measure();}
  measure(){
    this.view.requestMeasure({key:this,
      read:view=>{
        const viewport=view.scrollDOM.getBoundingClientRect();
        const lineEnds=new Map<number,number>();
        return Array.from(view.dom.querySelectorAll<HTMLElement>('.cm-ySelectionCaret')).flatMap(caret=>{
          const label=caret.querySelector<HTMLElement>('.cm-ySelectionInfo');
          if(!label)return [];
          const box=label.getBoundingClientRect(),style=getComputedStyle(label);
          const line=view.state.doc.lineAt(view.posAtDOM(caret));
          const inlineDiagnostic=caret.closest('.cm-line')?.querySelector(`.${inlineDiagnosticClass}`);
          const end=inlineDiagnostic?null:view.coordsAtPos(line.to);
          const hint=view.state.doc.length===0?view.dom.querySelector('.cm-placeholder')?.getBoundingClientRect():undefined;
          const codeEnd=end?Math.max(end.right,hint?.right??end.right,lineEnds.get(line.number)??end.right):undefined;
          const position=remoteLabelPosition(caret.getBoundingClientRect(),box,viewport,codeEnd);
          if(position.inline&&position.visible)lineEnds.set(line.number,position.left+Math.min(box.width,position.maxWidth));
          return [{caret,label,left:(parseFloat(style.left)||0)+position.left-box.left,
            top:(parseFloat(style.top)||0)+position.top-box.top,maxWidth:position.maxWidth,visible:position.visible,inline:position.inline,color:getComputedStyle(caret).borderLeftColor}];
        });
      },
      write:positions=>{for(const {caret,label,left,top,maxWidth,visible,inline,color} of positions){
        caret.setAttribute('aria-hidden','true');
        label.dataset.placement=inline?'line-end':'cursor';
        label.style.setProperty('--presence-color',color);
        label.style.left=`${left}px`;label.style.top=`${top}px`;label.style.maxWidth=`${maxWidth}px`;label.style.visibility=visible?'visible':'hidden';
      }},
    });
  }
},{eventObservers:{scroll(){this.measure();}}});
