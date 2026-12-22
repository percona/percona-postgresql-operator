region = 'us-central1-c'
testUrlPrefix = "https://percona-jenkins-artifactory-public.s3.amazonaws.com/cloud-pg-operator"
tests = []

// Targeted e2e tests for PRs:
// - With the "skip-e2e-tests" label, push builds do not run e2e tests and the PR check stays green.
// - With the "only-targeted-e2e-tests" label, push builds do not run e2e tests either.
// - A PR comment "/run init-deploy scaling" (or "/run tests=init-deploy,scaling") from a repository
//   collaborator starts a build (issueCommentTrigger) that runs only those tests, also when they
//   already passed on this commit. "/run group=backup" (or "groups=backup,pitr") runs the PR suite
//   tests of those groups from e2e-tests/tests.yaml; names and groups mix.
// - Plain "/run" or "/retest" runs the PR suite without the tests that already passed on this
//   commit, so it reruns only the failed ones (like Build Now).
// - Merge gate: with "only-targeted-e2e-tests", a push build without a passed e2e run on its commit
//   ends UNSTABLE, so the required Jenkins check is not green until a /run (or /retest) build passes
//   on that commit. A push that changes only .e2eignore files keeps the previous green result.
// - A test that failed on a PR keeps every later e2e build of the PR UNSTABLE until the test passes,
//   also on a later commit, so a /run of other tests cannot hide the failure. Failures of tests that
//   are no longer in the PR suite (renamed or removed) are ignored.
// - A new build stops the running one (abortPrevious), so the trigger matches only well-formed
//   commands; a typo such as "/run Init-Deploy" starts nothing. Unknown test or group names get a reply.
targetedTestsLabel = 'only-targeted-e2e-tests'
requestedTests = []
requestedGroups = []
waitingForTargetedRun = false
failedEarlierOnPR = []
prSuiteTests = []

boolean isCommentBuild() {
    return env.GITHUB_COMMENT != null
}

boolean isTargetedRun() {
    return requestedTests || requestedGroups
}

// Parses the first line of a "/run" or "/retest" comment into [tests: [...], groups: [...]].
// Both empty means the PR suite without the tests that already passed on this commit.
Map parseRunComment(String comment) {
    def line = comment.trim().split('\n')[0].trim()
    def words = line.split('\\s+')
    def usage = "Use '/run name1 name2', '/run tests=name1,name2' or '/run groups=group1,group2'."
    if (words[0] == '/retest') {
        if (words.size() > 1) {
            error "'/retest' takes no test names. Use '/run name1 name2' to run selected tests."
        }
        return [tests: [], groups: []]
    }
    if (words[0] != '/run') {
        error "The first line must start with '/run' or '/retest'."
    }
    def result = [tests: [], groups: []]
    for (int i = 1; i < words.size(); i++) {
        def word = words[i]
        def kind = 'tests'
        def eq = word.indexOf('=')
        if (eq >= 0) {
            def key = word.substring(0, eq)
            if (['test', 'tests'].contains(key)) {
                kind = 'tests'
            } else if (['group', 'groups'].contains(key)) {
                kind = 'groups'
            } else {
                error "Unknown option '${key}=' in '${line}'. ${usage}"
            }
            word = word.substring(eq + 1)
        }
        for (name in word.split(',')) {
            if (!name) {
                continue
            }
            if (!(name ==~ /[a-z0-9][a-z0-9-]*/)) {
                error "Invalid ${kind == 'groups' ? 'group' : 'test'} name '${name}' in '${line}'. ${usage}"
            }
            if (!result[kind].contains(name)) {
                result[kind].add(name)
            }
        }
    }
    if (!result.tests && !result.groups && words.size() > 1) {
        error "No test or group names in '${line}'."
    }
    return result
}

void readRunComment() {
    if (!isCommentBuild()) {
        return
    }
    echo "Build started by a comment from ${env.GITHUB_COMMENT_AUTHOR}: ${env.GITHUB_COMMENT}"
    try {
        def parsed = parseRunComment(env.GITHUB_COMMENT)
        requestedTests = parsed.tests
        requestedGroups = parsed.groups
    } catch (Exception e) {
        rejectRunComment(e.message)
    }
    if (requestedTests) {
        echo "Requested tests: ${requestedTests.join(', ')}"
    }
    if (requestedGroups) {
        echo "Requested groups: ${requestedGroups.join(', ')}"
    }
    if (!isTargetedRun()) {
        echo "Running the tests that did not pass on this commit yet."
    }
}

// Marks a commit on which a build ran e2e tests and all of them passed. "_" never occurs in test names.
String e2ePassedMarker() {
    return "${env.GIT_BRANCH}-${env.GIT_SHORT_COMMIT}_e2e-passed"
}

// Failure markers are kept per PR, not per commit: a test that failed on any commit of the PR stays
// listed until it passes, so a new push does not forget earlier failures.
String failedTestsPath() {
    return "s3://percona-jenkins-artifactory/${JOB_NAME}/failed-tests/"
}

void markTestFailed(String testName) {
    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        sh """
            touch failed-${testName}
            aws s3 cp --quiet failed-${testName} ${failedTestsPath()}${testName} || :
        """
    }
}

void clearTestFailed(String testName) {
    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        sh "aws s3 rm --quiet ${failedTestsPath()}${testName} || :"
    }
}

// Tests of the current PR suite whose latest run on this PR failed, in this build or an earlier one.
List failedTestsOnPR() {
    def out = ''
    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        out = sh(script: "aws s3 ls ${failedTestsPath()} || :", returnStdout: true).trim()
    }
    def failed = []
    for (line in out.split('\n')) {
        def parts = line.trim().tokenize(' ')
        if (parts && prSuiteTests.contains(parts[-1])) {
            failed.add(parts[-1])
        } else if (parts && parts.size() == 4) {
            echo "Ignoring the failure of ${parts[-1]}: it is not in the PR suite anymore."
        }
    }
    return failed
}

boolean e2ePassedOnCommit() {
    def status = 1
    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        status = sh(
            script: "aws s3api head-object --bucket percona-jenkins-artifactory --key ${JOB_NAME}/${env.GIT_SHORT_COMMIT}/${e2ePassedMarker()} >/dev/null 2>&1",
            returnStatus: true
        )
    }
    return status == 0
}

// Merge gate for PRs with the targeted label: the push build skips e2e tests, and its result keeps
// the required Jenkins check failed until an e2e run passes on this commit.
void requireTargetedRun() {
    if (e2ePassedOnCommit()) {
        echo "An e2e run already passed on ${env.GIT_SHORT_COMMIT}. Keeping the PR check green."
        return
    }
    waitingForTargetedRun = true
    currentBuild.result = 'UNSTABLE'
    currentBuild.description = "No e2e run on this commit yet: comment /run <test> ..."
    echo "No e2e run passed on ${env.GIT_SHORT_COMMIT} yet. The PR check stays failed until a '/run <test> ...' or '/retest' build passes on this commit."
}

void rejectRunComment(String reason) {
    needToRunTests = false
    pullRequest.comment("@${env.GITHUB_COMMENT_AUTHOR} Your comment did not start the tests: ${reason}${stoppedBuildNote()}")
    error reason
}

// disableConcurrentBuilds(abortPrevious) stops the running build as soon as a comment build is
// queued, before the comment is checked. Tell the author when a rejected comment did that.
String stoppedBuildNote() {
    def prev = currentBuild.previousBuild
    if (prev == null) {
        return ''
    }
    def stoppedByThis = prev.result == null ||
        (prev.result == 'ABORTED' && prev.startTimeInMillis + prev.duration >= currentBuild.timeInMillis - 60000)
    if (!stoppedByThis) {
        return ''
    }
    return " It also stopped build #${prev.number}; comment `/retest` (or repeat its `/run` command) to run those tests again."
}

boolean hasLabel(String label) {
    try {
        return pullRequest.labels.contains(label)
    } catch (Exception e) {
        echo "Could not read PR labels: ${e.message}"
    }
    return false
}

void createCluster(String CLUSTER_SUFFIX) {
    withCredentials([string(credentialsId: 'GCP_PROJECT_ID', variable: 'GCP_PROJECT'), file(credentialsId: 'gcloud-key-file', variable: 'CLIENT_SECRET_FILE')]) {
        sh """
            export KUBECONFIG=/tmp/$CLUSTER_NAME-${CLUSTER_SUFFIX}
            gcloud auth activate-service-account --key-file $CLIENT_SECRET_FILE
            gcloud config set project $GCP_PROJECT
            GKE_VERSION=\$(gcloud container get-server-config --zone ${region} --flatten='channels[].validVersions[]' --filter='channels.channel=STABLE' --format='value(channels.validVersions)' | sort -V | head -n1)
            if [ -z "\${GKE_VERSION}" ]; then
                echo "Failed to detect the minimum Kubernetes version from the GKE stable release channel"
                exit 1
            fi

            printf 'linuxConfig:\n  hugepageConfig:\n    hugepage_size2m: 1024\n' > ${WORKSPACE}/hugepages-config-${CLUSTER_SUFFIX}.yaml

            ret_num=0
            while [ \${ret_num} -lt 15 ]; do
                ret_val=0
                gcloud container clusters list --filter $CLUSTER_NAME-${CLUSTER_SUFFIX} --zone ${region}  --format='csv[no-heading](name)' | xargs gcloud container clusters delete --zone ${region} --quiet || true
                echo "Creating GKE cluster $CLUSTER_NAME-${CLUSTER_SUFFIX} with Kubernetes version \${GKE_VERSION} from the stable release channel"
                gcloud container clusters create $CLUSTER_NAME-${CLUSTER_SUFFIX} \
                    --zone=${region} \
                    --machine-type='n1-standard-4' \
                    --cluster-version="\${GKE_VERSION}" \
                    --num-nodes=3 \
                    --labels='delete-cluster-after-hours=6' \
                    --disk-size=30 \
                    --network=jenkins-vpc \
                    --subnetwork=jenkins-${CLUSTER_SUFFIX} \
                    --cluster-ipv4-cidr=/21 \
                    --enable-ip-alias \
                    --no-enable-autoupgrade \
                    --monitoring=NONE \
                    --logging=NONE \
                    --no-enable-managed-prometheus \
                    --system-config-from-file=${WORKSPACE}/hugepages-config-${CLUSTER_SUFFIX}.yaml \
                    --quiet && \
                kubectl create clusterrolebinding cluster-admin-binding --clusterrole cluster-admin --user jenkins@"$GCP_PROJECT".iam.gserviceaccount.com || ret_val=\$?
                if [ \${ret_val} -eq 0 ]; then break; fi
                ret_num=\$((ret_num + 1))
            done

            rm -f ${WORKSPACE}/hugepages-config-${CLUSTER_SUFFIX}.yaml

            if [ \${ret_num} -eq 15 ]; then
                gcloud container clusters list --filter $CLUSTER_NAME-${CLUSTER_SUFFIX} --zone ${region}  --format='csv[no-heading](name)' | xargs gcloud container clusters delete --zone ${region} --quiet || true
                exit 1
            fi
        """
   }
}

void shutdownCluster(String CLUSTER_SUFFIX) {
    withCredentials([string(credentialsId: 'GCP_PROJECT_ID', variable: 'GCP_PROJECT'), file(credentialsId: 'gcloud-key-file', variable: 'CLIENT_SECRET_FILE')]) {
        sh """
            export KUBECONFIG=/tmp/$CLUSTER_NAME-${CLUSTER_SUFFIX}
            gcloud auth activate-service-account --key-file $CLIENT_SECRET_FILE
            gcloud config set project $GCP_PROJECT
            for namespace in \$(kubectl get namespaces --no-headers | awk '{print \$1}' | grep -vE "^kube-|^openshift" | sed '/-operator/ s/^/1-/' | sort | sed 's/^1-//'); do
                kubectl delete deployments --all -n \$namespace --force --grace-period=0 || true
                kubectl delete sts --all -n \$namespace --force --grace-period=0 || true
                kubectl delete replicasets --all -n \$namespace --force --grace-period=0 || true
                kubectl delete poddisruptionbudget --all -n \$namespace --force --grace-period=0 || true
                kubectl delete services --all -n \$namespace --force --grace-period=0 || true
                kubectl delete pods --all -n \$namespace --force --grace-period=0 || true
            done
            kubectl get svc --all-namespaces || true
            gcloud container clusters delete --zone ${region} $CLUSTER_NAME-${CLUSTER_SUFFIX}
        """
   }
}

void deleteOldClusters(String FILTER) {
    withCredentials([string(credentialsId: 'GCP_PROJECT_ID', variable: 'GCP_PROJECT'), file(credentialsId: 'gcloud-key-file', variable: 'CLIENT_SECRET_FILE')]) {
        sh """
            if gcloud --version > /dev/null 2>&1; then
                gcloud auth activate-service-account --key-file $CLIENT_SECRET_FILE
                gcloud config set project $GCP_PROJECT
                for GKE_CLUSTER in \$(gcloud container clusters list --format='csv[no-heading](name)' --filter="$FILTER"); do
                    GKE_CLUSTER_STATUS=\$(gcloud container clusters list --format='csv[no-heading](status)' --filter="\$GKE_CLUSTER")
                    retry=0
                    while [ "\$GKE_CLUSTER_STATUS" == "PROVISIONING" ]; do
                        echo "Cluster \$GKE_CLUSTER is being provisioned, waiting before delete."
                        sleep 10
                        GKE_CLUSTER_STATUS=\$(gcloud container clusters list --format='csv[no-heading](status)' --filter="\$GKE_CLUSTER")
                        let retry+=1
                        if [ \$retry -ge 60 ]; then
                            echo "Cluster \$GKE_CLUSTER to delete is being provisioned for too long. Skipping..."
                            break
                        fi
                    done
                    gcloud container clusters delete --async --zone ${region} --quiet \$GKE_CLUSTER || true
                done
            fi
        """
   }
}

void pushLogFile(String FILE_NAME) {
    def LOG_FILE_PATH="e2e-tests/logs/${FILE_NAME}.log"
    def LOG_FILE_NAME="${FILE_NAME}.log"
    echo "Push logfile $LOG_FILE_NAME file to S3!"
    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        sh """
            S3_PATH=s3://percona-jenkins-artifactory-public/\$JOB_NAME/\$(git rev-parse --short HEAD)
            aws s3 ls \$S3_PATH/${LOG_FILE_NAME} || :
            aws s3 cp --content-type text/plain --quiet ${LOG_FILE_PATH} \$S3_PATH/${LOG_FILE_NAME} || :
        """
    }
}

void pushArtifactFile(String FILE_NAME) {
    echo "Push $FILE_NAME file to S3!"

    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        sh """
            touch ${FILE_NAME}
            S3_PATH=s3://percona-jenkins-artifactory/\$JOB_NAME/\$(git rev-parse --short HEAD)
            aws s3 ls \$S3_PATH/${FILE_NAME} || :
            aws s3 cp --quiet ${FILE_NAME} \$S3_PATH/${FILE_NAME} || :
        """
    }
}

void initTests() {
    echo "Populating tests into the tests array!"

    sh 'e2e-tests/select-tests.sh check'
    def pgVersionArg = env.PG_VER ? "--pg-version ${env.PG_VER}" : ""
    def selectTests = { String extraArgs ->
        return sh(
            script: "e2e-tests/select-tests.sh list --suite pr --platform gke ${pgVersionArg} ${extraArgs}",
            returnStdout: true
        ).trim().split('\n').findAll { it }
    }
    def records = selectTests('')
    prSuiteTests = records

    if (isTargetedRun()) {
        def suite = "the PR suite for GKE (e2e-tests/tests.yaml)"
        def unknown = requestedTests.findAll { !records.contains(it) }
        if (unknown) {
            rejectRunComment("not in ${suite}: ${unknown.join(', ')}")
        }
        def selected = [] + requestedTests
        def emptyGroups = []
        for (group in requestedGroups) {
            def groupTests = selectTests("--group ${group}")
            if (!groupTests) {
                emptyGroups.add(group)
            }
            selected.addAll(groupTests)
        }
        if (emptyGroups) {
            rejectRunComment("no tests of group(s) ${emptyGroups.join(', ')} in ${suite}.")
        }
        records = records.findAll { selected.contains(it) }
        echo "Running ${records.size()} selected test(s): ${records.join(', ')}"
    }

    for (int i=0; i<records.size(); i++) {
        tests.add(["name": records[i], "cluster": "NA", "result": "skipped", "time": "0"])
    }
    // Manual and comment builds that run tests also become the diff base for the next push.
    recordProcessedCommit = true

    // This run decides again whether e2e tests passed on this commit (merge gate).
    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        sh "aws s3 rm --quiet s3://percona-jenkins-artifactory/${JOB_NAME}/${env.GIT_SHORT_COMMIT}/${e2ePassedMarker()} || :"
    }

    // A /run comment with names reruns those tests even when they passed on this commit.
    // Their old pass markers are removed first, so a failure here is not hidden by a later /retest.
    if (isTargetedRun()) {
        clearPassMarkers()
    } else {
        markPassedTests()
    }
}

void clearPassMarkers() {
    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        for (int i=0; i<tests.size(); i++) {
            def file = "${env.GIT_BRANCH}-${env.GIT_SHORT_COMMIT}-${tests[i]["name"]}"
            sh "aws s3 rm --quiet s3://percona-jenkins-artifactory/${JOB_NAME}/${env.GIT_SHORT_COMMIT}/${file} || :"
        }
    }
    echo "Removed the pass markers of the ${tests.size()} selected test(s) on this commit"
}

void markPassedTests() {
    echo "Marking passed tests in the tests map!"

    withCredentials([aws(credentialsId: 'AMI/OVF', accessKeyVariable: 'AWS_ACCESS_KEY_ID', secretKeyVariable: 'AWS_SECRET_ACCESS_KEY')]) {
        sh """
            aws s3 ls "s3://percona-jenkins-artifactory/${JOB_NAME}/${env.GIT_SHORT_COMMIT}/" || :
        """

        for (int i=0; i<tests.size(); i++) {
            def testName = tests[i]["name"]
            def file = "${env.GIT_BRANCH}-${env.GIT_SHORT_COMMIT}-$testName"
            def retFileExists = sh(script: "aws s3api head-object --bucket percona-jenkins-artifactory --key ${JOB_NAME}/${env.GIT_SHORT_COMMIT}/${file} >/dev/null 2>&1", returnStatus: true)

            if (retFileExists == 0) {
                tests[i]["result"] = "passed"
            }
        }
    }
}

void printKubernetesStatus(String LOCATION, String CLUSTER_SUFFIX) {
    sh """
        export KUBECONFIG=/tmp/$CLUSTER_NAME-$CLUSTER_SUFFIX
        echo "========== KUBERNETES STATUS $LOCATION TEST =========="
        gcloud container clusters list|grep -E "NAME|$CLUSTER_NAME-$CLUSTER_SUFFIX "
        echo
        kubectl get nodes
        echo
        kubectl top nodes
        echo
        kubectl get pods --all-namespaces
        echo
        kubectl top pod --all-namespaces
        echo
        kubectl get events --field-selector type!=Normal --all-namespaces --sort-by=".lastTimestamp"
        echo "======================================================"
    """
}

String formatTime(def time) {
    if (!time || time == "N/A") return "N/A"

    try {
        def totalSeconds = time as Double
        def hours = (totalSeconds / 3600) as Integer
        def minutes = ((totalSeconds % 3600) / 60) as Integer
        def seconds = (totalSeconds % 60) as Integer

        return String.format("%02d:%02d:%02d", hours, minutes, seconds)

    } catch (Exception e) {
        println("Error converting time: ${e.message}")
        return time.toString()
    }
}

TestsReport = '| Test Name | Result | Time |\r\n| ----------- | -------- | ------ |'
TestsReportXML = '<testsuite name=\\"PG\\">\n'

void makeReport() {
    def wholeTestAmount = tests.size()
    def startedTestAmount = 0
    def totalTestTime = 0

    for (int i=0; i<tests.size(); i++) {
        def testName = tests[i]["name"]
        def testResult = tests[i]["result"]
        def testTime = tests[i]["time"]
        def testUrl = "${testUrlPrefix}/${env.GIT_BRANCH}/${env.GIT_SHORT_COMMIT}/${testName}.log"

        if (testTime instanceof Number) {
            totalTestTime += testTime
        }

        if (tests[i]["result"] != "skipped") {
            startedTestAmount++
        }
        TestsReport = TestsReport + "\r\n| " + testName + " | [" + testResult + "](" + testUrl + ") | " + formatTime(testTime) + " |"
        TestsReportXML = TestsReportXML + '<testcase name=\\"' + testName + '\\" time=\\"' + testTime + '\\"><'+ testResult +'/></testcase>\n'
    }
    TestsReport = TestsReport + "\r\n\r\n| Summary | Value |\r\n| ------- | ----- |"
    TestsReport = TestsReport + "\r\n| Tests Run | $startedTestAmount/$wholeTestAmount |"
    TestsReport = TestsReport + "\r\n| Job Duration | " + formatTime(currentBuild.duration / 1000) + " |"
    TestsReport = TestsReport + "\r\n| Total Test Time | "  + formatTime(totalTestTime) + " |"
    TestsReportXML = TestsReportXML + '</testsuite>\n'

    sh """
        echo "${TestsReportXML}" > TestsReport.xml
    """
}

void clusterRunner(String cluster) {
    def clusterCreated=0

    for (int i=0; i<tests.size(); i++) {
        if (tests[i]["result"] == "skipped" && currentBuild.nextBuild == null) {
            tests[i]["result"] = "failure"
            tests[i]["cluster"] = cluster
            if (clusterCreated == 0) {
                createCluster(cluster)
                clusterCreated++
            }
            runTest(i)
        }
    }

    if (clusterCreated >= 1) {
        shutdownCluster(cluster)
    }
}

void runTest(Integer TEST_ID) {
    def retryCount = 0
    def testName = tests[TEST_ID]["name"]
    def clusterSuffix = tests[TEST_ID]["cluster"]

    waitUntil {
        def timeStart = new Date().getTime()
        try {
            echo "The $testName test was started on cluster $CLUSTER_NAME-$clusterSuffix !"
            tests[TEST_ID]["result"] = "failure"

            timeout(time: 90, unit: 'MINUTES') {
                sh """
                    if [ ! -d "e2e-tests/logs" ]; then
                        mkdir "e2e-tests/logs"
                    fi
                    export KUBECONFIG=/tmp/$CLUSTER_NAME-$clusterSuffix
                    export PATH="\${KREW_ROOT:-\$HOME/.krew}/bin:\$PATH"
                    set -o pipefail
                    kubectl kuttl test --config e2e-tests/kuttl.yaml --test "^${testName}\$" |& tee e2e-tests/logs/${testName}.log
                """
            }
            pushArtifactFile("${env.GIT_BRANCH}-${env.GIT_SHORT_COMMIT}-$testName")
            clearTestFailed(testName)
            tests[TEST_ID]["result"] = "passed"
            return true
        }
        catch (exc) {
            printKubernetesStatus("AFTER","$clusterSuffix")
            echo "Test $testName has failed!"
            // A test stopped by a newer build or by hand did not fail; only a real failure (or its own
            // timeout) is kept for the PR.
            def interrupted = exc instanceof org.jenkinsci.plugins.workflow.steps.FlowInterruptedException &&
                !exc.causes.any { it.class.name.contains('ExceededTimeout') }
            if (retryCount >= 1 || currentBuild.nextBuild != null) {
                if (currentBuild.nextBuild == null && !interrupted) {
                    markTestFailed(testName)
                }
                currentBuild.result = 'FAILURE'
                return true
            }
            retryCount++
            return false
        }
        finally {
            def timeStop = new Date().getTime()
            def durationSec = (timeStop - timeStart) / 1000
            tests[TEST_ID]["time"] = durationSec
            pushLogFile("$testName")
            echo "The $testName test was finished!"
        }
    }
}

void prepareNode() {
    sh """
        sudo curl -sLo /usr/local/bin/kubectl https://dl.k8s.io/release/\$(curl -sL https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl && sudo chmod +x /usr/local/bin/kubectl
        kubectl version --client --output=yaml

        curl -fsSL https://get.helm.sh/helm-v3.20.0-linux-amd64.tar.gz | sudo tar -C /usr/local/bin --strip-components 1 -xzf - linux-amd64/helm

        sudo curl -fsSL https://github.com/mikefarah/yq/releases/download/v4.44.1/yq_linux_amd64 -o /usr/local/bin/yq && sudo chmod +x /usr/local/bin/yq
        sudo curl -fsSL https://github.com/jqlang/jq/releases/download/jq-1.7.1/jq-linux64 -o /usr/local/bin/jq && sudo chmod +x /usr/local/bin/jq

        curl -fsSL https://github.com/kubernetes-sigs/krew/releases/latest/download/krew-linux_amd64.tar.gz | tar -xzf -
        ./krew-linux_amd64 install krew
        export PATH="\${KREW_ROOT:-\$HOME/.krew}/bin:\$PATH"

        kubectl krew install assert

        # v0.24.0 kuttl version
        kubectl krew install --manifest-url https://raw.githubusercontent.com/kubernetes-sigs/krew-index/b913fddcbdb8e7d2b3d837ec159460671bb22796/plugins/kuttl.yaml
        echo \$(kubectl kuttl --version) is installed

        sudo tee /etc/yum.repos.d/google-cloud-sdk.repo << EOF
[google-cloud-cli]
name=Google Cloud CLI
baseurl=https://packages.cloud.google.com/yum/repos/cloud-sdk-el7-x86_64
enabled=1
gpgcheck=1
repo_gpgcheck=0
gpgkey=https://packages.cloud.google.com/yum/doc/rpm-package-key.gpg
EOF
        sudo yum install -y make google-cloud-cli google-cloud-cli-gke-gcloud-auth-plugin
    """
}

boolean isManualBuild() {
    def causes = currentBuild.getBuildCauses('hudson.model.Cause$UserIdCause')
    return !causes.isEmpty()
}

def skipRequested() {
    if (hasLabel('skip-e2e-tests')) {
        echo "PR has the 'skip-e2e-tests' label. Skipping e2e tests."
        return true
    }
    if (hasLabel(targetedTestsLabel)) {
        echo "PR has the '${targetedTestsLabel}' label. Push builds skip e2e tests; comment '/run <test> ...' to run tests or '/retest' to run the ones that did not pass."
        return true
    }
    return false
}

List gitChangedFiles(String base) {
    return sh(script: "git diff --name-only ${base} HEAD", returnStdout: true).trim().split('\n').findAll{it}
}

boolean onlyIgnoredFiles(List files, List excludedFilesRegex) {
    return files.every{changed -> excludedFilesRegex.any{regex -> changed ==~ regex}}
}

// The commit of the last build that finished is the base of the diff for the next push build, and
// that build's result is what a push of only .e2eignore files inherits. The commit is written in
// the post stage, so a build stopped by a newer push (abortPrevious) does not move the base.
lastProcessedCommitFile = "last-processed-commit.txt"
recordProcessedCommit = false
needToRunTests = true
void checkE2EIgnoreFiles() {
    if (isManualBuild() || isCommentBuild()) {
        echo "This is a manual rebuild or a /run or /retest comment. Forcing pipeline execution."
        return
    }
    recordProcessedCommit = true

    def e2eignoreFile = ".e2eignore"
    if ( ! fileExists(e2eignoreFile) ) {
        echo "No $e2eignoreFile file found. Proceeding with execution."
        return
    }

    def excludedFiles = readFile(e2eignoreFile).split('\n').collect{it.trim()}.findAll{it}
    echo "Excluded files: $excludedFiles"
    // Use placeholder so the * in ".*" (from **) is not replaced by [^/]*
    def excludedFilesRegex = excludedFiles.collect{
        it.replace("**", ".__STARSTAR__").replace("*", "[^/]*").replace(".__STARSTAR__", ".*")
    }

    // A PR that changes only .e2eignore files (docs, README) needs no e2e tests at all, whatever
    // earlier builds of the PR did. Files that came in with a merge of the target branch do not count.
    def mergeBase = sh(script: "git merge-base HEAD origin/$CHANGE_TARGET 2>/dev/null || :", returnStdout: true).trim()
    // Without the merge base the changes are unknown, so the tests run.
    def prFiles = ['<unknown: no merge base with origin/' + CHANGE_TARGET + '>']
    if (mergeBase) {
        prFiles = gitChangedFiles(mergeBase)
        echo "Files changed by the PR: $prFiles"
        if (onlyIgnoredFiles(prFiles, excludedFilesRegex)) {
            needToRunTests = false
            echo "The PR changes only e2eignore files. Skipping e2e tests."
            return
        }
    } else {
        echo "Could not find the merge base of HEAD and origin/$CHANGE_TARGET."
    }

    def lastProcessedCommitHash = ""
    def lastProcessedResult = null
    def build = currentBuild.previousBuild
    while (build != null) {
        // A stopped or superseded build did not test its commit. Builds made before the commit was written
        // in the post stage may hold one anyway.
        if (build.result == null || build.result == 'ABORTED' || build.result == 'NOT_BUILT') {
            echo "Build #$build.number did not finish. Checking earlier builds."
            build = build.previousBuild
            continue
        }
        try {
            echo "Checking previous build: #$build.number"
            copyArtifacts(projectName: env.JOB_NAME, selector: specific("$build.number"), filter: lastProcessedCommitFile)
            lastProcessedCommitHash = readFile(lastProcessedCommitFile).trim()
            lastProcessedResult = build.result
            echo "Last processed commit hash: $lastProcessedCommitHash (build #$build.number, $lastProcessedResult)"
            break
        } catch (Exception e) {
            echo "No $lastProcessedCommitFile found in build $build.number. Checking earlier builds."
        }
        build = build.previousBuild
    }

    def changedFiles = prFiles
    if (lastProcessedCommitHash == "") {
        echo "This is the first run. Using merge base as the starting point for the diff."
    } else {
        def commitExists = sh(script: "git cat-file -e $lastProcessedCommitHash 2>/dev/null", returnStatus: true) == 0
        if (commitExists) {
            echo "Processing changes since last processed commit: $lastProcessedCommitHash"
            changedFiles = gitChangedFiles(lastProcessedCommitHash)
        } else {
            echo "Commit hash $lastProcessedCommitHash does not exist in the current repository. Using merge base as the starting point for the diff."
            lastProcessedResult = null
        }
    }
    echo "Changed files: $changedFiles"

    needToRunTests = !onlyIgnoredFiles(changedFiles, excludedFilesRegex)

    if (skipRequested()) {
        def ignoredOnly = !needToRunTests
        needToRunTests = false
        if (!hasLabel('skip-e2e-tests')) {
            if (ignoredOnly && lastProcessedResult == 'SUCCESS') {
                echo "All changed files are e2eignore files, and the previous build passed. Keeping the PR check green."
            } else {
                requireTargetedRun()
            }
        }
        return
    }
    if (needToRunTests) {
        echo "Some changed files are outside of the e2eignore list. Proceeding with execution."
    } else if (lastProcessedResult != null && lastProcessedResult != 'SUCCESS') {
        echo "All changed files are e2eignore files, and build #$build.number of $lastProcessedCommitHash was unsuccessful. Propagating its state."
        currentBuild.result = lastProcessedResult
        error "Skipping execution as non-significant changes detected and previous build was unsuccessful."
    } else {
        echo "All changed files are e2eignore files. Aborting pipeline execution."
    }
}

void saveProcessedCommit() {
    if (!recordProcessedCommit || currentBuild.result == 'ABORTED' || currentBuild.nextBuild != null) {
        return
    }
    sh """
        echo \$(git rev-parse HEAD) > $lastProcessedCommitFile
    """
    archiveArtifacts "$lastProcessedCommitFile"
}

def isPRJob = false
if (env.CHANGE_URL) {
    isPRJob = true
}

pipeline {
    environment {
        CLOUDSDK_CORE_DISABLE_PROMPTS = 1
        CLEAN_NAMESPACE = 1
        OPERATOR_NS = 'pg-operator'
        GIT_SHORT_COMMIT = sh(script: 'git rev-parse --short HEAD', , returnStdout: true).trim()
        VERSION = "${env.GIT_BRANCH}-${env.GIT_SHORT_COMMIT}"
        CLUSTER_NAME = sh(script: "echo jen-pg-${env.CHANGE_ID}-${GIT_SHORT_COMMIT}-${env.BUILD_NUMBER} | tr '[:upper:]' '[:lower:]'", , returnStdout: true).trim()
        AUTHOR_NAME = sh(script: "echo ${CHANGE_AUTHOR_EMAIL} | awk -F'@' '{print \$1}'", , returnStdout: true).trim()
    }
    agent {
        label 'docker-x64-min'
    }
    options {
        disableConcurrentBuilds(abortPrevious: true)
        copyArtifactPermission("$JOB_NAME/PR-*")
    }
    triggers {
        // Only well-formed commands start a build (and stop the running one); see parseRunComment.
        issueCommentTrigger('(?s)^\\s*(/retest|/run([ \\t]+((tests?|groups?)=)?[a-z0-9][a-z0-9-]*(,[a-z0-9][a-z0-9-]*)*,?)*)[ \\t]*(\\r?\\n.*)?$')
    }
    stages {
        stage('Check Ignore Files') {
            when {
                expression {
                    isPRJob
                }
            }
            steps {
                readRunComment()
                checkE2EIgnoreFiles()
            }
        }
        stage('Prepare') {
            when {
                expression {
                    isPRJob && needToRunTests
                }
            }
            steps {
                prepareNode()
                initTests()
                script {
                    if (AUTHOR_NAME == 'null') {
                        AUTHOR_NAME = sh(script: "git show -s --pretty=%ae | awk -F'@' '{print \$1}'", , returnStdout: true).trim()
                    }
                    for (comment in pullRequest.comments) {
                        println("Author: ${comment.user}, Comment: ${comment.body}")
                        if (comment.user.equals('JNKPercona')) {
                            println("delete comment")
                            comment.delete()
                        }
                    }
                }
                withCredentials([file(credentialsId: 'cloud-secret-file', variable: 'CLOUD_SECRET_FILE'), file(credentialsId: 'cloud-minio-secret-file', variable: 'CLOUD_MINIO_SECRET_FILE')]) {
                    sh '''
                        cp $CLOUD_SECRET_FILE e2e-tests/conf/cloud-secret.yml
                        cp $CLOUD_MINIO_SECRET_FILE e2e-tests/conf/cloud-secret-minio-gw.yml
                    '''
                }
                stash includes: "**", name: "sourceFILES"
                deleteOldClusters("jen-pg-$CHANGE_ID")
            }
        }
        stage('Build docker image') {
            when {
                expression {
                    isPRJob && needToRunTests
                }
            }
            steps {
                withCredentials([usernamePassword(credentialsId: 'hub.docker.com', passwordVariable: 'PASS', usernameVariable: 'USER')]) {
                    sh '''
                        DOCKER_TAG=perconalab/percona-postgresql-operator:$VERSION
                        docker_tag_file='results/docker/TAG'
                        mkdir -p $(dirname ${docker_tag_file})
                        echo ${DOCKER_TAG} > "${docker_tag_file}"
                            sg docker -c "
                                echo '\$PASS' | docker login -u '\$USER' --password-stdin
                                export RELEASE=0
                                export IMAGE=\$DOCKER_TAG
                                docker buildx use multiarch 2>/dev/null || docker buildx create --name multiarch --use
                                make build
                                docker logout
                            "
                        sudo rm -rf build
                    '''
                }
                stash includes: 'results/docker/TAG', name: 'IMAGE'
                archiveArtifacts 'results/docker/TAG'
            }
        }
        stage('Check licenses') {
            when {
                expression {
                    isPRJob && needToRunTests
                }
            }
            parallel {
             stage('GoLicenseDetector test') {
                 steps {
                     sh """
                         mkdir -p $WORKSPACE/src/github.com/percona
                         ln -s $WORKSPACE $WORKSPACE/src/github.com/percona/percona-postgresql-operator
                         GO_VERSION=\$(sed -n 's/^go //p' $WORKSPACE/go.mod)
                         sg docker -c "
                             docker run \
                                 --rm \
                                 -v $WORKSPACE/src/github.com/percona/percona-postgresql-operator:/go/src/github.com/percona/percona-postgresql-operator \
                                 -w /go/src/github.com/percona/percona-postgresql-operator \
                                 -e GO111MODULE=on \
                                 golang:\${GO_VERSION} sh -c '
                                     go install github.com/google/go-licenses@latest;
                                     /go/bin/go-licenses csv github.com/percona/percona-postgresql-operator/v3/cmd/postgres-operator \
                                         | cut -d , -f 3 \
                                         | sort -u \
                                         > go-licenses-new || :
                                 '
                         "
                         diff -u e2e-tests/license/compare/go-licenses go-licenses-new
                     """
                 }
             }
            }
        }
        stage('Run E2E tests') {
            when {
                expression {
                    isPRJob && needToRunTests
                }
            }
            options {
                timeout(time: 3, unit: 'HOURS')
            }
            parallel {
                stage('cluster1') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster1')
                    }
                }
                stage('cluster2') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster2')
                    }
                }
                stage('cluster3') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster3')
                    }
                }
                stage('cluster4') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster4')
                    }
                }
                stage('cluster5') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster5')
                    }
                }
                stage('cluster6') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster6')
                    }
                }
                stage('cluster7') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster7')
                    }
                }
                stage('cluster8') {
                    agent {
                        label 'docker-x64-min'
                    }
                    steps {
                        prepareNode()
                        unstash "sourceFILES"
                        clusterRunner('cluster8')
                    }
                }
            }
        }
    }
    post {
        always {
            script {
                saveProcessedCommit()
                echo "CLUSTER ASSIGNMENTS\n" + tests.toString().replace("], ","]\n").replace("]]","]").replaceFirst("\\[","")

                if (needToRunTests && (currentBuild.result == null || currentBuild.result == 'SUCCESS')) {
                    failedEarlierOnPR = failedTestsOnPR()
                    if (failedEarlierOnPR) {
                        currentBuild.result = 'UNSTABLE'
                        currentBuild.description = "Failed earlier on this PR: ${failedEarlierOnPR.join(', ')}"
                        echo "Tests that failed earlier on this PR and have not passed since: ${failedEarlierOnPR.join(', ')}. The PR check stays failed until they pass."
                    } else if (tests && tests.every { it.result == 'passed' }) {
                        pushArtifactFile(e2ePassedMarker())
                    }
                }

                if (currentBuild.result != null && currentBuild.result != 'SUCCESS' && currentBuild.nextBuild == null && !waitingForTargetedRun) {
                    try {
                        slackSend channel: "@${AUTHOR_NAME}", color: '#FF0000', message: "[${JOB_NAME}]: build ${currentBuild.result}, ${BUILD_URL} owner: @${AUTHOR_NAME}"
                    }
                    catch (exc) {
                        slackSend channel: '#cloud-dev-ci', color: '#FF0000', message: "[${JOB_NAME}]: build ${currentBuild.result}, ${BUILD_URL} owner: @${AUTHOR_NAME}"
                    }
                }
                if (needToRunTests) {
                    if (isPRJob && currentBuild.nextBuild == null) {
                        for (comment in pullRequest.comments) {
                            println("Author: ${comment.user}, Comment: ${comment.body}")
                            if (comment.user.equals('JNKPercona')) {
                                println("delete comment")
                                comment.delete()
                            }
                        }
                        makeReport()
                        junit testResults: '*.xml', healthScaleFactor: 1.0
                        archiveArtifacts '*.xml'

                        unstash 'IMAGE'
                        def IMAGE = sh(returnStdout: true, script: "cat results/docker/TAG").trim()
                        if (failedEarlierOnPR) {
                            TestsReport = "Failed earlier on this PR and not passed since: ${failedEarlierOnPR.join(', ')}. The PR check stays failed until they pass. To rerun them, comment:\r\n\r\n```\r\n/run ${failedEarlierOnPR.join(' ')}\r\n```\r\n\r\n" + TestsReport
                        }
                        if (isTargetedRun()) {
                            TestsReport = "Selected tests only, started by `/run` from @${env.GITHUB_COMMENT_AUTHOR}. Other tests did not run in this build.\r\n\r\n" + TestsReport
                        }
                        TestsReport = TestsReport + "\r\n\r\ncommit: ${env.CHANGE_URL}/commits/${env.GIT_COMMIT}\r\nimage: `${IMAGE}`\r\n"
                        pullRequest.comment(TestsReport)
                    }
                    deleteOldClusters("$CLUSTER_NAME")
                    sh """
                        sudo docker system prune --volumes -af
                    """
                }
                deleteDir()
            }
        }
    }
}
