import { PageLayout } from '@/components/page-layout';
import { DocumentLibrary } from '@/features/knowledge/document-library';

export default function KnowledgePage() {
    return (
        <PageLayout>
            <DocumentLibrary />
        </PageLayout>
    );
}
