# MCP Nutanix

Nutanix Prism Central API와 상호작용하는 Model Context Protocol (MCP) 서버입니다.


1. Prism Central 인스턴스에 연결
2. VM 관리 (목록 조회, 생성, 전원 켜기, 리소스 확장)
3. Subnet 조회

## 인증 설정

서버는 MCP 프롬프트를 통한 대화형 인증을 지원합니다.

## 서버 모드

### SSE 서버 모드

`SERVER_MODE=sse` 또는 `SERVER_PORT`가 설정되면 SSE 모드로 실행되며 HTTP 엔드포인트를 제공합니다:

- `GET /sse` - SSE 엔드포인트
- `POST /message` - MCP 메시지 엔드포인트

**환경 변수:**
- `SERVER_MODE` - "sse"로 설정 시 SSE 모드 활성화 (선택사항, SERVER_PORT 사용 가능)
- `SERVER_PORT` - SSE 서버 포트 (선택사항, 기본값: 8080)
- `BASE_URL` - 서버 기본 URL (Kubernetes Service와 Ingress 사용 시 유용)

## 배포

### Kubernetes 배포

SSE 모드를 사용하여 Kubernetes에 배포할 수 있습니다.

**1. 인증 정보 Secret 생성:**

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: nutanix-credentials
type: Opaque
stringData:
  endpoint: "your-prism-central-ip-or-hostname"
  username: "your-username"
  password: "your-password"
  template-uuid: "your-template-uuid"  # 선택사항
```

**2. 서버 배포:**

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nutanix-mcp-server
spec:
  replicas: 1
  selector:
    matchLabels:
      app: nutanix-mcp-server
  template:
    metadata:
      labels:
        app: nutanix-mcp-server
    spec:
      containers:
        - name: nutanix-mcp-server
          image: nutanix-mcp:v1
          imagePullPolicy: Always
          ports:
            - containerPort: 8080
              name: http
          env:
            - name: SERVER_MODE
              value: sse
            - name: SERVER_PORT
              value: "8080"
            - name: NUTANIX_ENDPOINT
              valueFrom:
                secretKeyRef:
                  name: nutanix-credentials
                  key: endpoint
            - name: NUTANIX_USERNAME
              valueFrom:
                secretKeyRef:
                  name: nutanix-credentials
                  key: username
            - name: NUTANIX_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: nutanix-credentials
                  key: password
            - name: NUTANIX_TEMPLATE_UUID
              valueFrom:
                secretKeyRef:
                  name: nutanix-credentials
                  key: template-uuid
                  optional: true
```

**3. 서버 접근:**

배포 후 다음 주소로 접근 가능합니다:
- `http://<ip>:<port>/sse` - SSE 엔드포인트
- `http://<ip>:<port>/message` - 메시지 엔드포인트

## 사용법

### VM 작업

**VM 목록:**
- `vm_list` - 모든 VM 목록 조회
- `vm_count` - VM 개수 조회

**VM 생성 및 관리:**
- `vm_create` - 템플릿에서 새 VM 생성
  - 파라미터: `name`, `vm_uuid` (템플릿 UUID), `num_vcpus`, `memory_mb`, `network_uuid`
- `vm_power_state_on` - VM 전원 켜기
  - 파라미터: `vm_uuid`
- `vm_increase_cpus` - VM vCPU 개수 증가
  - 파라미터: `vm_uuid`, `num_vcpus`
- `vm_increase_memory` - VM 메모리 증가
  - 파라미터: `vm_uuid`, `memory_mb`

### Subnet 작업

**Subnet 목록:**
- `subnet_list` - 모든 Subnet 목록 조회
- `subnet_count` - Subnet 개수 조회


## 제한사항

- 응답 크기는 MCP 프로토콜에 의해 제한됨
- 큰 응답 크기의 리소스는 오류를 발생시킬 수 있음
- VM과 Subnet 리소스만 지원
- VM 작업은 CPU와 메모리 증가만 지원 (감소 불가)
