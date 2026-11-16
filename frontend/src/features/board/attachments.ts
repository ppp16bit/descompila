// Attachments are browser-owned references, never uploaded or synchronized.
export const maxAttachments = 8;
export function attachmentURL(value:string):string|null{
 try{const url=new URL(value);return url.protocol==='https:'||url.protocol==='http:'?url.href:null;}catch{return null;}
}
export function attachmentIssue(file:Pick<File,'type'|'size'>):string|null{
 if(!['image/png','image/jpeg','image/webp','image/gif','application/pdf'].includes(file.type))return 'Escolha uma imagem PNG, JPG, WebP, GIF ou um PDF.';
 if(file.size>20*1024*1024)return 'O arquivo é muito grande. Escolha um arquivo menor.';
 return null;
}
export type BoardAttachment={id:number;name:string;url:string;kind:'image'|'pdf'|'link';objectURL:boolean};
