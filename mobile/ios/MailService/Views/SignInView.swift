import SwiftUI

struct SignInView: View {
    @EnvironmentObject private var session: AppSession
    @State private var server = ""
    @State private var username = ""
    @State private var password = ""
    @State private var busy = false
    @State private var errorText: String?
    @FocusState private var field: Field?

    private enum Field { case server, username, password }

    private var ready: Bool {
        !server.trimmingCharacters(in: .whitespaces).isEmpty
            && !username.trimmingCharacters(in: .whitespaces).isEmpty
            && !password.isEmpty
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    VStack(spacing: 10) {
                        RoundedRectangle(cornerRadius: 14)
                            .fill(Color.primary)
                            .frame(width: 56, height: 56)
                            .overlay(
                                Text("M")
                                    .font(.system(size: 30, weight: .bold))
                                    .foregroundStyle(Color(uiColor: .systemBackground))
                            )
                        Text("MailService")
                            .font(.title2.weight(.bold))
                        Text("Sign in with your dashboard account.")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 8)
                    .listRowBackground(Color.clear)
                }

                if let notice = session.notice {
                    Section {
                        Label(notice, systemImage: "info.circle")
                    }
                }

                Section {
                    TextField("Server address", text: $server, prompt: Text("mail.example.com"))
                        .keyboardType(.URL)
                        .textContentType(.URL)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .focused($field, equals: .server)
                        .submitLabel(.next)
                        .onSubmit { field = .username }
                    TextField("Username", text: $username)
                        .textContentType(.username)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .focused($field, equals: .username)
                        .submitLabel(.next)
                        .onSubmit { field = .password }
                    SecureField("Password", text: $password)
                        .textContentType(.password)
                        .focused($field, equals: .password)
                        .submitLabel(.go)
                        .onSubmit { submit() }
                } footer: {
                    Text("The address you open the dashboard at. It must use HTTPS.")
                }

                if let errorText {
                    Section {
                        Text(errorText)
                            .foregroundStyle(.red)
                    }
                }

                Section {
                    Button {
                        submit()
                    } label: {
                        HStack {
                            Spacer()
                            if busy {
                                ProgressView()
                            } else {
                                Text("Sign in").fontWeight(.semibold)
                            }
                            Spacer()
                        }
                    }
                    .disabled(busy || !ready)
                }
            }
            .navigationTitle("Sign in")
            .navigationBarTitleDisplayMode(.inline)
            .onAppear {
                if server.isEmpty { server = session.lastServer }
            }
        }
    }

    private func submit() {
        guard ready, !busy else { return }
        busy = true
        errorText = nil
        let server = self.server
        let username = self.username.trimmingCharacters(in: .whitespaces)
        let password = self.password
        Task {
            do {
                try await session.signIn(server: server, username: username, password: password)
                self.password = ""
            } catch {
                errorText = error.localizedDescription
            }
            busy = false
        }
    }
}
