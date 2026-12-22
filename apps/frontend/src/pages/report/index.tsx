import { Button, Text, View } from '@tarojs/components';
import Taro, { useRouter } from '@tarojs/taro';
import { useMemo } from 'react';

import { getHistoryDetail } from '@/features/history/api';
import { getRecentScore, getReport } from '@/features/quiz/api';
import { ReportDetails, ReviewPage } from '@/features/quiz/report_details';
import type { Report } from '@/features/quiz/types';
import { isResourceId } from '@/features/quiz/uuid';
import { usePolling } from '@/hooks/use_polling';
import { ApiError } from '@/lib/api/response';

type Detail = Awaited<ReturnType<typeof getHistoryDetail>>;
type Review = Report & { detail?: Pick<Detail, 'quiz' | 'averageDurationMs' | 'userId'> };

function createLoader(submissionId: string) {
    // 题目不随建议生成而变化，后续轮询只更新复盘内容。
    let detail: Review['detail'];
    let reportOnly = false;
    return async (): Promise<Review> => {
        if (!detail && !reportOnly) {
            try {
                const { report, quiz, averageDurationMs, userId } = await getHistoryDetail(submissionId);
                detail = { quiz, averageDurationMs, userId };
                return { ...report, detail };
            } catch (error) {
                if (error instanceof ApiError && (error.status === 401 || error.status === 403 || error.code === 40100)) throw error;
                // 原题暂时不可用时，仍可查看评分、选项编号和解析。
                reportOnly = true;
            }
        }
        return { ...(await getReport(submissionId, detail?.userId)), detail };
    };
}

function ReportPageContent({ submissionId }: { submissionId: string }) {
    const load = useMemo(() => createLoader(submissionId), [submissionId]);
    const score = getRecentScore(submissionId);
    const { value: report, error, retry } = usePolling(load, score ? { ...score, status: 'pending' } : undefined);

    if (!report) {
        return (
            <View className="mx-auto mt-8 block max-w-112 text-center">
                <Text aria-live="polite">{error || '正在查询复盘…'}</Text>
                {error ? (
                    <Button className="sleeve-button mt-4 sleeve-action" onClick={retry}>
                        继续查询
                    </Button>
                ) : null}
            </View>
        );
    }
    return <ReportDetails report={report} detail={report.detail} error={error} retry={retry} />;
}

export default function ReportPage() {
    const { submissionId } = useRouter().params;
    return (
        <ReviewPage label="LINER NOTES / 闯关复盘" backLabel="返回闯关" onBack={() => Taro.switchTab({ url: '/pages/index/index' })}>
            {isResourceId(submissionId) ? (
                <ReportPageContent key={submissionId} submissionId={submissionId} />
            ) : (
                <Text className="mx-auto mt-8 block max-w-112 text-center">缺少有效的作答 ID。</Text>
            )}
        </ReviewPage>
    );
}
