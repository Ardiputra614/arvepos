import { WithPage, useTitle } from "@/runtime/page";
import { Card, PageHeader } from "@/components/ui";
import { SocialUploadForm } from "@/components/social-upload-form";
import { socialUploadStatus } from "@/app/actions/sosmed";
// Super Admin: unggah gambar/video promosi ke Cloudinary lalu simpan sebagai DRAFT Buffer (tidak diterbitkan otomatis).

/* eslint-disable @typescript-eslint/no-explicit-any */
export default function SocialUploadPage() {
  useTitle("Upload media sosial");
  return (
    <WithPage<any> name="admin-sosmed">
      {(data) => {
  const status = data.status;

  return (
    <>
      <PageHeader title="Upload media sosial" />
      <div className="space-y-4">
        <Card className="max-w-3xl p-4">
          <p className="text-sm text-muted">
            Pilih gambar/video untuk diunggah langsung dari browser ke Cloudinary, lalu disimpan sebagai <b>draft</b> di Buffer. File tidak lewat server aplikasi dan
            tidak ada yang diterbitkan otomatis: periksa dan terbitkan dari Buffer.
          </p>
          {!status.cloudinary || !status.buffer ? (
            <p className="mt-3 rounded-lg bg-danger-soft px-3 py-2 text-sm text-danger">
              Belum siap: {[!status.cloudinary && "Cloudinary (CLOUDINARY_* di .env)", !status.buffer && "Buffer (BUFFER_PUBLISHER_CLI dan BUFFER_CREDENTIALS di .env)"].filter(Boolean).join(" dan ")}.
            </p>
          ) : null}
        </Card>
        <SocialUploadForm />
      </div>
    </>
  );
      }}
    </WithPage>
  );
}
