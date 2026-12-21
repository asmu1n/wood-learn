import { withSession } from '@/features/auth/session';
import { request, upload } from '@/lib/api/client';

export interface Document {
    documentId: string;
    fileName: string;
    // 已保存的历史文档仍可能返回 pdf。
    fileType: 'txt' | 'md' | 'docx' | 'pdf';
    size: number;
    status: 'pending' | 'ready';
    retryExhausted: boolean;
    chunkCount: number;
    createdAt: string;
    error?: string;
}

interface DocumentPage {
    items: Document[];
    page: number;
    pageSize: number;
}

export const documentsPath = '/api/knowledge/documents';

export function listDocuments(page: number) {
    return withSession(async ({ token, userId }) => ({
        ...(await request<DocumentPage>(`${documentsPath}?page=${page}&pageSize=10`, { token })),
        userId
    }));
}

export function uploadDocument(filePath: string, fileName: string, userId?: string) {
    return withSession(
        ({ token }) =>
            upload<Document>(documentsPath, {
                filePath,
                fileName,
                token,
                formData: { fileName }
            }),
        userId
    );
}

export function deleteDocument(documentId: string, userId: string) {
    return withSession(({ token }) => request<null>(`${documentsPath}/${encodeURIComponent(documentId)}`, { method: 'DELETE', token }), userId);
}

export function retryDocumentIndex(documentId: string, userId: string) {
    return withSession(({ token }) => request<null>(`${documentsPath}/${encodeURIComponent(documentId)}/retry`, { method: 'POST', token }), userId);
}
