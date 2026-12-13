import { Button, Text, View } from '@tarojs/components';
import Taro from '@tarojs/taro';
import { useCallback, useRef, useState } from 'react';

import { usePolling } from '@/hooks/use-polling';

import { cn } from '@/lib/cn';

import { deleteDocument, listDocuments, retryDocumentIndex, uploadDocument, type Document } from './api';
import { chooseDocument, validateDocument } from './file-picker';

export interface SelectedDocument {
    id: string;
    name: string;
    userId: string;
}

const label: Record<Document['status'], string> = {
    pending: '等待索引就绪',
    ready: '可用于出题'
};

const statusTone: Record<Document['status'], string> = {
    pending: 'bg-accent-soft text-accent-ink',
    ready: 'bg-success-soft text-success'
};

export function DocumentLibrary({ onChoose }: { onChoose?: (document: SelectedDocument) => void }) {
    const [page, setPage] = useState(1);
    return <DocumentPage key={page} page={page} goToPage={setPage} onChoose={onChoose} />;
}

function DocumentPage({
    page,
    goToPage,
    onChoose
}: {
    page: number;
    goToPage: (page: number) => void;
    onChoose?: (document: SelectedDocument) => void;
}) {
    const load = useCallback(async () => {
        const result = await listDocuments(page);
        const pending = result.items.some(({ status, retryExhausted }) => status === 'pending' && !retryExhausted);
        return { ...result, status: pending ? 'running' : 'completed' };
    }, [page]);
    const { value, error, retry } = usePolling(load);
    const [actionError, setActionError] = useState('');
    const [busy, setBusy] = useState(false);
    const action = useRef(false);

    async function run(operation: () => Promise<void>) {
        if (action.current) {
            return;
        }
        action.current = true;
        setBusy(true);
        setActionError('');
        try {
            await operation();
        } catch (cause) {
            setActionError(cause instanceof Error ? cause.message : '操作失败，请重试');
        } finally {
            action.current = false;
            setBusy(false);
        }
    }

    async function add() {
        await run(async () => {
            const file = await chooseDocument();
            if (!file) {
                return;
            }
            try {
                validateDocument(file);
                await uploadDocument(file.path, file.name, value?.userId);
                if (page === 1) {
                    retry();
                } else {
                    goToPage(1);
                }
            } finally {
                file.release?.();
            }
        });
    }

    async function remove(doc: Document, userId: string) {
        await run(async () => {
            const { confirm } = await Taro.showModal({ title: '删除文档', content: `删除「${doc.fileName}」？` });
            if (!confirm) {
                return;
            }
            await deleteDocument(doc.documentId, userId);
            if (page > 1 && value?.items.length === 1) {
                goToPage(page - 1);
            } else {
                retry();
            }
        });
    }

    return (
        <View className={cn(onChoose && 'mt-3 border-t border-solid border-line pt-3')}>
            {onChoose ? (
                <Text className="block text-sm text-muted">选择一份已就绪的文档</Text>
            ) : (
                <>
                    <Button
                        className="m-0 flex w-full flex-col items-center rounded-2xl border border-dashed border-accent bg-paper px-4 py-6 text-center leading-relaxed text-accent-ink shadow-paper disabled:opacity-55"
                        disabled={busy || undefined}
                        onClick={() => void add()}
                    >
                        <Text aria-hidden className="text-3xl leading-none">
                            ＋
                        </Text>
                        <Text className="mt-2 text-base font-extrabold">{busy ? '正在处理' : '上传文档'}</Text>
                        <Text className="mt-1 text-xs text-muted">TXT、Markdown、DOCX · 最大 10 MiB</Text>
                    </Button>
                    <Text className="mt-5 mb-3 block text-lg font-extrabold">我的文档</Text>
                </>
            )}
            {actionError || error ? (
                <Text className="mt-2 block rounded-xl bg-danger-soft px-3 py-2 text-sm text-danger">{actionError || error}</Text>
            ) : null}
            {value?.items.length ? (
                <View className="mt-2 divide-y divide-solid divide-line overflow-hidden rounded-2xl border border-solid border-line bg-white shadow-paper">
                    {value.items.map((doc) => (
                        <View key={doc.documentId} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
                            <View className="min-w-0 flex-1">
                                <Text className="block font-bold break-all">{doc.fileName}</Text>
                                <View className="mt-2 flex flex-wrap items-center gap-2">
                                    <Text
                                        className={cn(
                                            'rounded-full px-2 py-1 text-xs font-bold',
                                            doc.retryExhausted ? 'bg-danger-soft text-danger' : statusTone[doc.status]
                                        )}
                                    >
                                        {doc.retryExhausted ? '索引失败' : label[doc.status]}
                                    </Text>
                                    <Text className="text-xs text-muted">{doc.chunkCount} 个片段</Text>
                                </View>
                                {doc.error ? <Text className="mt-1 block text-sm text-danger">{doc.error}</Text> : null}
                            </View>
                            {doc.retryExhausted && (
                                <Button
                                    disabled={busy || undefined}
                                    onClick={() =>
                                        void run(async () => {
                                            await retryDocumentIndex(doc.documentId, value.userId);
                                            retry();
                                        })
                                    }
                                >
                                    重试索引
                                </Button>
                            )}
                            {onChoose ? (
                                <Button
                                    className="m-0 flex min-h-8 w-fit max-w-full shrink-0 items-center justify-center gap-2 rounded-full border border-solid border-line bg-accent-soft px-3 py-1 text-center text-xs leading-tight font-extrabold text-accent-ink [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                                    disabled={doc.status !== 'ready' || undefined}
                                    onClick={() => onChoose({ id: doc.documentId, name: doc.fileName, userId: value.userId })}
                                >
                                    选择
                                </Button>
                            ) : (
                                <Button
                                    className="m-0 flex min-h-8 w-fit max-w-full shrink-0 items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                                    disabled={busy || undefined}
                                    onClick={() => void remove(doc, value.userId)}
                                >
                                    删除
                                </Button>
                            )}
                        </View>
                    ))}
                </View>
            ) : value || !error ? (
                <View className="mt-2 rounded-2xl border border-solid border-line bg-white px-4 py-5 text-center shadow-paper">
                    <Text className="text-sm text-muted">{value ? (page === 1 ? '暂无文档' : '本页没有文档') : '正在加载文档'}</Text>
                </View>
            ) : null}
            <View className="mt-3 flex flex-wrap gap-2">
                {page > 1 ? (
                    <Button
                        className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                        disabled={busy || undefined}
                        onClick={() => goToPage(page - 1)}
                    >
                        上一页
                    </Button>
                ) : null}
                {value && value.items.length === value.pageSize ? (
                    <Button
                        className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                        disabled={busy || undefined}
                        onClick={() => goToPage(page + 1)}
                    >
                        下一页
                    </Button>
                ) : null}
                <Button
                    className="m-0 flex min-h-8 w-fit max-w-full items-center justify-center gap-2 rounded-full border border-solid border-line bg-paper px-3 py-1 text-center text-xs leading-tight font-extrabold text-muted [&[disabled]]:text-muted! [&[disabled]]:opacity-55"
                    disabled={busy || undefined}
                    onClick={retry}
                >
                    {error ? '重试查询' : '刷新文档'}
                </Button>
            </View>
        </View>
    );
}
