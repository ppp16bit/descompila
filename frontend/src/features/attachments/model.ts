const acceptedTypes = ['image/png', 'image/jpeg', 'image/webp', 'image/gif', 'application/pdf'];
export const attachmentTypes = acceptedTypes.join(',');
export function attachmentURL(value:string):string|null{
 try{const url=new URL(value);return url.protocol==='https:'||url.protocol==='http:'?url.href:null;}catch{return null;}
}
export function attachmentIssue(file:Pick<File,'type'|'size'>, maxBytes:number):string|null{
 if(!acceptedTypes.includes(file.type))return 'Escolha uma imagem PNG, JPG, WebP, GIF ou um PDF.';
 if(file.size>maxBytes)return 'O arquivo é muito grande. Escolha um arquivo menor.';
 return null;
}
export type AttachmentKind = 'image' | 'pdf' | 'link';
